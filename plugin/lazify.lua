-- Loaded by lazy.nvim when :Lazify / :LazifyClose is first invoked
-- (declare `cmd = { "Lazify", "LazifyClose" }` in the spec) or at startup
-- when the plugin is not lazy-loaded.
if vim.g.loaded_lazify then
  return
end
vim.g.loaded_lazify = true

require("lazify").setup()
