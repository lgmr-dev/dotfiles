describe("managed runtime check", function()
  local function check_with_treesitter_plugin(source)
    local runtime, config = vim.fn.tempname(), vim.fn.tempname()
    assert(vim.fn.mkdir(runtime, "p") == 1)
    assert(vim.fn.mkdir(config .. "/lua/plugins", "p") == 1)
    assert(vim.fn.mkdir(config .. "/lua/util", "p") == 1)
    assert(vim.uv.fs_copyfile(_G.TEST_REPO_ROOT .. "/nvim/lua/util/sync_check.lua", config .. "/lua/util/sync_check.lua"))
    vim.fn.writefile({ "{}" }, config .. "/lazy-lock.json")
    vim.fn.writefile({ source }, config .. "/lua/plugins/treesitter.lua")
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
    vim.fn.delete(config, "rf")
    return result
  end

  it("rejects a runtime when a parser process reports a missing parser", function()
    local result = check_with_treesitter_plugin(
      "return { { opts = { dotfiles_parsers = { 'absent' }, dotfiles_bundled_parsers = {} } } }"
    )
    assert.equals(1, result.code, result.stderr)
    assert.matches("missing parser: absent", result.stderr, 1, true)
  end)

  it("rejects a runtime when a signal stops a parser process", function()
    local result = check_with_treesitter_plugin("vim.uv.kill(vim.uv.os_getpid(), 'sigkill')")
    assert.equals(1, result.code, result.stderr)
  end)
end)
