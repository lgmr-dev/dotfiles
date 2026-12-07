local repo_root = _G.TEST_REPO_ROOT
local fh = assert(io.open(repo_root .. "/nvim/lua/plugins/markdown.lua", "r"))
local src = fh:read("*a")
fh:close()

describe("markdown rendering plugin", function()
  it("declares render-markdown.nvim", function()
    assert.is_truthy(src:match('"MeanderingProgrammer/render%-markdown%.nvim"'))
  end)
end)
