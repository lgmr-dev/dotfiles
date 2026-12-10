return {
  {
    "epwalsh/obsidian.nvim",
    ft = { "markdown" },
    dependencies = { "nvim-lua/plenary.nvim" },
    config = function()
      local notes_path = require("util.notes_path").resolve()
      if vim.fn.isdirectory(notes_path) ~= 1 then
        return
      end
      require("obsidian").setup({
        workspaces = {
          { name = "notes", path = notes_path },
        },
        ui = { enable = false },
      })
    end,
  },
}
