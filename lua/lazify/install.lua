-- Build hook for lazy.nvim (see README.md "Neovim integration").
--
-- Downloads the prebuilt lazify binary for this platform from GitHub
-- Releases into `bin/lazify` inside the plugin, and falls back to a local
-- `go build` when the download is unavailable (no release for the platform,
-- no network, no curl...).
--
-- The module returns a table so the spec can call it like this:
--   build = function(plugin)
--     loadfile(plugin.dir .. "/lua/lazify/install.lua")().install(plugin.dir)
--   end
-- It also works without arguments (`:lua require("lazify.install").install()`),
-- deriving the plugin root from this file's location.
local M = {}

M.repo = "hosackm/lazify" -- "owner/repo" on GitHub
M.binary = "lazify"

-- .../lazify/lua/lazify/install.lua -> .../lazify
local this_file = debug.getinfo(1, "S").source:sub(2):gsub("/+", "/")
local plugin_root = vim.fn.fnamemodify(this_file, ":h:h:h")

--- Runs `cmd` (list form) and returns success plus the captured output.
---@param cmd string[]
---@return boolean ok, string output
local function run(cmd)
  local out = vim.trim(vim.fn.system(cmd))
  return vim.v.shell_error == 0, out
end

--- Maps this machine to the GOOS/GOARCH pairs the release workflow builds.
---@return string goos, string goarch
function M.platform()
  local goos = vim.fn.has("mac") == 1 and "darwin" or "linux"
  local arch = (jit and jit.arch) or vim.fn.trim(vim.fn.system("uname -m"))
  local goarch = ({ x64 = "amd64", arm64 = "arm64", ["aarch64"] = "arm64", x86_64 = "amd64" })[arch]
  if not goarch then
    error("lazify: unsupported architecture " .. arch)
  end
  return goos, goarch
end

--- Make the plugin's `bin/` directory and return the binary path inside it.
---@param root string
---@return string dir, string binary
local function bin_paths(root)
  local dir = root .. "/bin"
  vim.fn.mkdir(dir, "p")
  return dir, dir .. "/" .. M.binary
end

local function chmod_executable(path)
  -- 0755; fall back to the chmod command if libuv's binding is unavailable.
  local ok = pcall(vim.uv.fs_chmod, path, tonumber("755", 8))
  if not ok then
    run({ "chmod", "755", path })
  end
end

--- Checks the first bytes of `path` against the executable format the OS
--- can run (Mach-O on darwin, ELF on linux). Catches a release that shipped
--- the wrong build under an asset's name.
---@param path string
---@param goos string
---@return boolean
function M.has_binary_magic(path, goos)
  local fd = vim.uv.fs_open(path, "r", 438)
  if not fd then
    return false
  end
  local data = vim.uv.fs_read(fd, 4, 0) -- returns data, err
  vim.uv.fs_close(fd)
  if type(data) ~= "string" then
    return false
  end
  if goos == "darwin" then
    -- Mach-O 64-bit little endian, or the universal (fat) wrapper.
    local macho64 = string.char(0xcf, 0xfa, 0xed, 0xfe)
    local fat = string.char(0xca, 0xfe, 0xba, 0xbe)
    return data == macho64 or data == fat
  end
  return data:sub(1, 4) == string.char(0x7f) .. "ELF"
end

--- Downloads the release asset for this platform. Returns true, or false plus
--- the reason so the caller can fall back to `go build`.
---@param root string
---@return boolean ok, string? err
function M.download(root)
  local _, binary = bin_paths(root)
  if vim.fn.executable("curl") ~= 1 then
    return false, "curl not found on $PATH"
  end

  local goos, goarch = M.platform()
  local asset = ("%s-%s-%s"):format(M.binary, goos, goarch)
  -- LAZIFY_VERSION pins a tag (e.g. "v0.1.1"); otherwise take "latest".
  local version = vim.env.LAZYIFY_VERSION
  if version and version ~= "" then
    version = version:match("^v") and version or "v" .. version
  end
  local base = version
      and ("https://github.com/%s/releases/download/%s"):format(M.repo, version)
    or ("https://github.com/%s/releases/latest/download"):format(M.repo)
  local url = base .. "/" .. asset

  local tmp = binary .. ".download"
  local ok, out = run({ "curl", "-fsSL", "--retry", "2", "--connect-timeout", "10", "-o", tmp, url })
  if not ok then
    os.remove(tmp)
    return false, ("download of %s failed: %s"):format(url, out)
  end
  -- curl -f already rejects HTTP errors, but guard against a tiny/HTML body
  -- (e.g. a proxy page) so we never "install" something that is not the binary.
  local size = vim.fn.getfsize(tmp)
  if not size or size < 1024 then
    os.remove(tmp)
    return false, ("downloaded %s is unexpectedly small (%s bytes)"):format(asset, tostring(size))
  end
  if not M.has_binary_magic(tmp, goos) then
    os.remove(tmp)
    return false, ("downloaded %s is not a %s executable"):format(asset, goos)
  end

  os.remove(binary)
  local renamed, err = os.rename(tmp, binary)
  if not renamed then
    os.remove(tmp)
    return false, ("cannot move download into place: %s"):format(tostring(err))
  end
  chmod_executable(binary)
  return true
end

--- Fallback: build from the plugin's own sources with the local Go toolchain.
---@param root string
---@return boolean ok, string? err
function M.build_from_source(root)
  if vim.fn.executable("go") ~= 1 then
    return false, "neither a release download nor `go build` is possible: go not found on $PATH"
  end
  local _, binary = bin_paths(root)
  local cmd = ("cd %s && go build -o %s ./cmd/player"):format(
    vim.fn.shellescape(root),
    vim.fn.shellescape(binary)
  )
  local ok, out = run(cmd)
  if not ok then
    os.remove(binary)
    return false, "go build failed: " .. out
  end
  chmod_executable(binary)
  return true
end

--- Installs `bin/lazify` for this platform into the plugin at `root`.
--- Raises an error if neither the download nor the source build succeeds,
--- so lazy.nvim surfaces the failure in `:Lazy`.
---@param root? string Plugin root directory; defaults to this plugin's.
---@param opts? { notify?: boolean }
---@return boolean ok
function M.install(root, opts)
  opts = opts or {}
  root = vim.fn.fnamemodify(root or plugin_root, ":p:h")
  local goos, goarch = M.platform()
  local _, binary = bin_paths(root)
  local target = ("%s-%s"):format(goos, goarch)

  local notify = opts.notify ~= false and vim.notify or function() end
  local ok, err = M.download(root)
  if ok then
    notify(("lazify: downloaded %s release %s"):format(target, vim.fn.fnamemodify(binary, ":t")))
    return true
  end
  notify(("lazify: %s; building from source with `go build`"):format(err), vim.log.levels.WARN)

  ok, err = M.build_from_source(root)
  if not ok then
    error("lazify: install failed: " .. err)
  end
  notify("lazify: built " .. binary .. " from source")
  return true
end

return M
