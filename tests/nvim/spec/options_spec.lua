describe("vim-options", function()
  it("listchars use tab/trail/nbsp (NOT space=·)", function()
    local lc = vim.opt.listchars:get()
    assert.is_not_nil(lc.tab)
    assert.is_not_nil(lc.trail)
    assert.is_not_nil(lc.nbsp)
    assert.is_nil(lc.space) -- regression guard
  end)

  it(":EditQuery is removed (it clashed with :E -> :Explore)", function()
    local cmds = vim.api.nvim_get_commands({})
    assert.is_nil(cmds.EditQuery, ":EditQuery user command should be deleted so :E<Enter> reaches netrw")
  end)

  it(":E user command exists", function()
    local cmds = vim.api.nvim_get_commands({})
    assert.is_not_nil(cmds.E, ":E user command is missing")
  end)
end)
