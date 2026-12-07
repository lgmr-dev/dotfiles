-- which-key.nvim must keep the <leader>? buffer-local keymap popup. We inspect
-- the spec by dofile (same approach as debugging_spec) so the assertion holds
-- without the plugin being cloned.
describe("which-key spec", function()
  local repo_root = _G.TEST_REPO_ROOT

  local function which_key_spec()
    local specs = dofile(repo_root .. "/nvim/lua/plugins/which-key.lua")
    for _, spec in ipairs(specs) do
      if spec[1] == "folke/which-key.nvim" then
        return spec
      end
    end
    return nil
  end

  it("registers the <leader>? buffer-local keymap popup", function()
    local spec = which_key_spec()
    assert.is_not_nil(spec)
    assert.is_table(spec.keys)
    local found
    for _, k in ipairs(spec.keys) do
      if k[1] == "<leader>?" then
        found = k
        break
      end
    end
    assert.is_not_nil(found, "<leader>? keymap missing from which-key spec")
    assert.are.equal("function", type(found[2]))
    assert.is_truthy(found.desc)
  end)
end)
