local repo_root = _G.TEST_REPO_ROOT
local matrix = dofile(repo_root .. "/tests/nvim/language_matrix.lua")
local fixtures = repo_root .. "/tests/nvim/fixtures/"

local function installed_parsers()
  local set = {}
  for _, p in ipairs(require("plugins.treesitter")[1].opts.dotfiles_parsers) do
    set[p] = true
  end
  return set
end

describe("language smoke (Tier 1)", function()
  local parsers = installed_parsers()
  local conform_fts = require("plugins.conform").opts.formatters_by_ft

  after_each(function()
    vim.cmd("silent! %bwipeout!")
  end)

  for _, row in ipairs(matrix) do
    it("detects filetype " .. row.filetype .. " for " .. row.fixture, function()
      vim.cmd.edit(vim.fn.fnameescape(fixtures .. row.fixture))
      assert.are.equal(row.filetype, vim.bo.filetype, row.fixture .. " filetype mismatch")
    end)

    it("matches conform formatters for " .. row.fixture, function()
      local got = conform_fts[row.filetype] or {}
      assert.are.same(row.formatters, got, "formatters_by_ft[" .. row.filetype .. "] drifted from the matrix")
    end)

    if row.parser and not row.bundled then
      it("installs the " .. row.parser .. " parser for " .. row.fixture, function()
        assert.is_truthy(parsers[row.parser], row.parser .. " is in the matrix but not in treesitter_parsers")
      end)
    end
  end
end)
