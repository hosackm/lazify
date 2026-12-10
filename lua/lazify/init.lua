-- Neovim host for the lazify TUI (see README.md "Neovim integration").
--
-- :Lazify opens (or closes) a floating terminal window running the binary;
-- :LazifyClose closes it. Whenever the window goes away for any reason
-- (:q, `q` in terminal mode, WinClosed...) the job is signalled and lazify
-- shuts down gracefully, leaving go-librespot playing untouched.
local M = {}

---@class LazifyOpts
---@field binary? string Explicit binary path. Default: `bin/lazify` inside the plugin (installed by the `build` hook), then `lazify` on $PATH.
---@field env? table<string,string> Extra environment variables for the binary, e.g. { LAZIFY_URL = "http://host:3678" }.
---@field theme? table<string,string|string[]> Highlight groups consulted for the TUI theme, per role (text, dim, accent, ok, warn, err, box_edge). Each role may be a group name or an ordered list of fallbacks; override to re-map, set to {} to keep the TUI default for that role.
---@field args? string[] Extra command-line arguments for the binary, e.g. { "-no-artwork" }.
---@field width? number Window width in columns or a fraction of the UI (0 < w < 1). Default: 0.6
---@field height? number Window height in lines or a fraction of the UI (0 < h < 1). Default: 0.8

M.config = {
  binary = nil,
  env = {},
  args = {},
  width = 0.6,
  height = 0.8,
}

-- .../lazify/lua/lazify/init.lua -> .../lazify
local this_file = debug.getinfo(1, "S").source:sub(2):gsub("/+", "/")
local plugin_dir = vim.fn.fnamemodify(this_file, ":h:h:h")

--- Live window/buffer/job ids of the open player (nil when closed).
M.state = {
  win = nil, ---@type integer?
  buf = nil, ---@type integer?
  job = nil, ---@type integer?
  closing = false, ---@type boolean true while we are stopping the job ourselves
  cfg = nil, ---@type LazifyOpts? options the current job was opened with
}
local state = M.state

--- Re-fits the floating window to the current editor size. Called on
--- WinResized (Ctrl-W resizes of the float itself) and VimResized

local function notify(msg, level)
  vim.notify(msg, level or vim.log.levels.INFO, { title = "lazify" })
end

--- Highlight groups consulted for the TUI theme. Roles map onto the
--- theme roles the Go binary understands (see internal/ui/theme.go);
--- each role lists fallbacks tried in order.
local default_theme_groups = {
  text = { "Normal" },
  dim = { "Comment", "LineNr" },
  accent = { "Special", "Keyword" },
  ok = { "DiagnosticOk", "DiffAdd" },
  warn = { "WarningMsg", "DiagnosticWarn" },
  err = { "DiagnosticError", "DiffDelete" },
  box_edge = { "FloatBorder", "WinSeparator" },
}

--- Resolves a highlight group's foreground to "#rrggbb", following
--- highlight links. Returns nil when the group doesn't exist or has no
--- explicit foreground (inherited colors can't be resolved here).
local function hl_fg(name)
  local ok, hl = pcall(vim.api.nvim_get_hl, 0, { name = name, link = true })
  if not ok or type(hl) ~= "table" or hl.fg == nil then
    return nil
  end
  return string.format("#%06x", hl.fg)
end

--- Builds the LAZIFY_THEME_* environment for the TUI from the active
--- colorscheme. Roles whose groups don't resolve are omitted so the Go
--- side keeps its defaults for them.
---@param cfg LazifyOpts
---@return table<string,string>
local function theme_env(cfg)
  local groups = vim.tbl_deep_extend("force", default_theme_groups, cfg.theme or {})
  local env = {}
  for role, candidates in pairs(groups) do
    for _, group in ipairs(type(candidates) == "table" and candidates or { candidates }) do
      local hex = hl_fg(group)
      if hex then
        env["LAZIFY_THEME_" .. role:upper()] = hex
        break
      end
    end
  end
  return env
end

---@param value number
---@param total number
---@param default number
local function dim(value, total, default)
  value = value or default
  if value > 0 and value < 1 then
    value = math.floor(total * value + 0.5)
  end
  return math.max(1, math.floor(value))
end

--- (outer terminal resizes). Neovim resizes the terminal job's pty
--- along with the window, so the TUI inside receives SIGWINCH and
--- re-renders; the float's own dimensions are what need updating.
local function refit()
  if not (state.win and vim.api.nvim_win_is_valid(state.win)) then
    return
  end
  local cfg = state.cfg or M.config
  local width = dim(cfg.width, vim.o.columns, 0.6)
  local height = dim(cfg.height, vim.o.lines, 0.8)
  if vim.g.lazify_debug then
    local f = io.open("/tmp/lazify-refit.log", "a")
    if f then
      f:write(os.date("%H:%M:%S") .. " refit: target " .. width .. "x" .. height .. "\n")
      f:close()
    end
  end
  pcall(vim.api.nvim_win_set_config, state.win, {
    relative = "editor",
    width = width,
    height = height,
    col = math.floor((vim.o.columns - width) / 2),
    row = math.floor((vim.o.lines - height) / 2),
  })
end

--- Picks the lazify executable to run: explicit `opts.binary`, the copy the
--- build hook installed into the plugin's `bin/`, then whatever is on $PATH.
---@return string binary, string? err
local function resolve_binary(cfg)
  if cfg.binary and cfg.binary ~= "" then
    local bin = vim.fn.expand(cfg.binary)
    if vim.fn.executable(bin) == 1 then
      return bin
    end
    return "lazify", ("configured binary %s is not executable"):format(bin)
  end

  local bundled = plugin_dir .. "/bin/lazify"
  if vim.fn.executable(bundled) == 1 then
    return bundled
  end
  if vim.fn.executable("lazify") == 1 then
    return "lazify"
  end
  return "lazify", ("no lazify binary found (expected %s); run `:Lazy build lazify` or install lazify on $PATH"):format(bundled)
end

--- Stops the job and closes the window. Safe to call when nothing is open.
function M.close()
  local win = state.win
  local job = state.job
  state.win, state.job = nil, nil
  if win and vim.api.nvim_win_is_valid(win) then
    state.closing = true
    pcall(vim.api.nvim_win_close, win, true)
  end
  -- Closing the pty sends SIGHUP; lazify catches SIGHUP/SIGTERM/SIGINT and
  -- exits cleanly. on_exit then wipes the buffer.
  if job then
    state.closing = true
    pcall(vim.fn.jobstop, job)
  end
end

--- Opens the floating player window. Does nothing if it is already open.
---@param cfg? LazifyOpts
function M.open(cfg)
  cfg = cfg or M.config
  if state.win and vim.api.nvim_win_is_valid(state.win) then
    return
  end

  local binary, err = resolve_binary(cfg)
  if err then
    notify(err, vim.log.levels.ERROR)
    return
  end

  local cmd = { binary }
  vim.list_extend(cmd, cfg.args or {})

  local width = dim(cfg.width, vim.o.columns, 0.6)
  local height = dim(cfg.height, vim.o.lines, 0.8)

  local buf = vim.api.nvim_create_buf(false, true)
  local win = vim.api.nvim_open_win(buf, true, {
    relative = "editor",
    width = width,
    height = height,
    col = math.floor((vim.o.columns - width) / 2),
    row = math.floor((vim.o.lines - height) / 2),
    style = "minimal",
    border = "rounded",
    title = " lazify ",
  })
  vim.wo[win].winhighlight = "Normal:NormalFloat,FloatBorder:FloatBorder"

  local job ---@type integer?

  local function on_exit(_, code)
    vim.schedule(function()
      -- Only clear our own handle: a fast close→reopen may have already
      -- replaced state.job with the new job's id.
      if state.job == job then
        state.job = nil
      end
      -- The job ended on its own (TUI `q`, an error, ...) or because we
      -- closed the window. Tear the rest down either way.
      if state.win == win and vim.api.nvim_win_is_valid(win) then
        state.win = nil
        pcall(vim.api.nvim_win_close, win, true)
      end
      if state.buf == buf then
        state.buf = nil
      end
      if vim.api.nvim_buf_is_valid(buf) then
        pcall(vim.api.nvim_buf_delete, buf, { force = true })
      end
      local expected = state.closing
      state.closing = false
      if code ~= 0 and not expected then
        notify(("lazify exited with status %d"):format(code), vim.log.levels.WARN)
      end
    end)
  end

  -- `termopen` uses the current buffer, so the window must be focused (it is,
  -- because nvim_open_win entered it). `env` is merged with the parent env.
  state.win, state.buf, state.cfg = win, buf, cfg
  -- Colors from the active colorscheme first, then explicit opts.env wins.
  -- LAZIFY_IN_NVIM tells the TUI it is inside Neovim's :terminal (which
  -- cannot draw graphics): TERM_PROGRAM=rex is inherited in that case and
  -- must not trigger the kitty-graphics path.
  local env = vim.tbl_extend("force", theme_env(cfg), { LAZIFY_IN_NVIM = "1" }, cfg.env or {})
  -- `termopen` rejects an empty `env` table (E475), so only pass it when set.
  local job_opts = { on_exit = on_exit }
  if not vim.tbl_isempty(env) then
    job_opts.env = env
  end
  local ok, jid = pcall(vim.fn.termopen, cmd, job_opts)
  job = jid
  if not ok or not job or job == 0 then
    state.win, state.buf = nil, nil
    pcall(vim.api.nvim_win_close, win, true)
    pcall(vim.api.nvim_buf_delete, buf, { force = true })
    notify("lazify: failed to start " .. binary .. ": " .. tostring(job), vim.log.levels.ERROR)
    return
  end
  state.job = job

  -- Entering the buffer lands in terminal mode so keys reach the TUI right away.
  vim.api.nvim_create_autocmd("BufEnter", {
    buffer = buf,
    callback = function()
      vim.cmd.startinsert()
    end,
  })

  -- `q` in terminal mode closes the player. Delete this mapping if you'd
  -- rather have `q` reach the TUI itself.
  vim.keymap.set("t", "q", function()
    M.close()
  end, { buffer = buf, silent = true, desc = "Close lazify" })

  vim.cmd.startinsert()
end

--- Closes the player if it is open, opens it otherwise.
function M.toggle()
  if state.win and vim.api.nvim_win_is_valid(state.win) then
    M.close()
  else
    M.open(M.config)
  end
end

---@param opts? LazifyOpts
function M.setup(opts)
  M.config = vim.tbl_deep_extend("force", M.config, opts or {})

  vim.api.nvim_create_user_command("Lazify", function()
    M.toggle()
  end, { desc = "Toggle the lazify Spotify player" })
  vim.api.nvim_create_user_command("LazifyClose", function()
    M.close()
  end, { desc = "Close the lazify Spotify player" })

  -- Any way of closing the window (:q, WinClosed, `:close`...) must take the
  -- job down with it; otherwise the terminal job would keep running in a
  -- hidden buffer.
  if not M._win_closed_au then
    M._win_closed_au = vim.api.nvim_create_autocmd("WinClosed", {
      callback = function(args)
        if state.win and tonumber(args.match) == state.win then
          M.close()
        end
      end,
    })
  end

  -- Keep the float sized to the editor. WinResized fires for resizes of
  -- the float itself (Ctrl-W +, mouse drags); VimResized for resizes of
  -- the whole editor (outer terminal). Without this the TUI stays at
  -- whatever size the float had when it opened.
  if not M._resize_au then
    M._resize_au = vim.api.nvim_create_autocmd({ "WinResized", "VimResized" }, {
      group = vim.api.nvim_create_augroup("lazify_resize", { clear = true }),
      callback = function(args)
        if vim.g.lazify_debug then
          local f = io.open("/tmp/lazify-refit.log", "a")
          if f then
            f:write(os.date("%H:%M:%S") .. " autocmd " .. args.event
              .. " match=" .. vim.inspect(args.match) .. " win=" .. tostring(state.win) .. "\n")
            f:close()
          end
        end
        if args.event == "WinResized" then
          -- args.match is a list of resized window ids on newer Neovim,
          -- but a plain string (or nil) on some versions; normalize.
          local resized = args.match
          if type(resized) == "string" then
            resized = vim.split(resized, ",", { trimempty = true })
          elseif type(resized) ~= "table" or vim.tbl_isempty(resized) then
            resized = {}
          end
          for _, w in ipairs(resized) do
            if state.win and tonumber(w) == state.win then
              refit()
              break
            end
          end
        else
          refit()
        end
      end,
    })
  end
end

return M
