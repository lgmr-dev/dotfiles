describe("managed runtime check", function()
  it("reports a parser failure of a child process together with a plugin failure", function()
    local runtime = vim.fn.tempname()
    assert(vim.fn.mkdir(runtime, "p") == 1)
    local config = _G.TEST_REPO_ROOT .. "/nvim"
    local result = vim
      .system({
        vim.v.progpath,
        "--headless",
        "-i",
        "NONE",
        "--cmd",
        "lua vim.opt.rtp:prepend(vim.env.DOTFILES_NVIM_CONFIG)",
        "--clean",
        "+lua require('util.sync_check').run()",
        "+cquit 2",
      }, { text = true, env = { DOTFILES_NVIM_CONFIG = config, DOTFILES_NVIM_RUNTIME = runtime } })
      :wait(60000)
    vim.fn.delete(runtime, "rf")
    assert.equals(1, result.code, result.stderr)
    assert.matches("plugin differs from lock: ", result.stderr, 1, true)
    assert.matches("missing parser: ", result.stderr, 1, true)
  end)
end)
