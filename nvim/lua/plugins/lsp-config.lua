return {
  {
    "williamboman/mason.nvim",
    cmd = "Mason",
    config = function()
      local registry = require("util.mason_registry").prepare()
      require("mason").setup({
        install_root_dir = require("util.managed_runtime").path("mason"),
        registries = { registry },
        ui = {
          border = "rounded",
          icons = {
            package_installed = "✓",
            package_pending = "➜",
            package_uninstalled = "✗",
          },
        },
      })
    end,
  },
  {
    "WhoIsSethDaniel/mason-tool-installer.nvim",
    event = "VeryLazy",
    cmd = {
      "MasonToolsInstall",
      "MasonToolsInstallSync",
      "MasonToolsUpdate",
      "MasonToolsUpdateSync",
      "MasonToolsClean",
    },
    dependencies = { "williamboman/mason.nvim" },
    config = function()
      require("mason-tool-installer").setup({
        ensure_installed = require("util.mason_tools").ensure_installed(),
        auto_update = false,
        run_on_start = true,
      })
    end,
  },
  {
    "neovim/nvim-lspconfig",
    event = { "BufReadPre", "BufNewFile" },
    dependencies = { "williamboman/mason.nvim", "hrsh7th/cmp-nvim-lsp" },
    config = function()
      local capabilities = require("cmp_nvim_lsp").default_capabilities()

      vim.lsp.log.set_level("ERROR")

      local clangd_cmd = { "clangd", "--background-index", "--clang-tidy" }

      local function get_neocmake_cmd()
        local exe = "neocmakelsp"
        if vim.fn.has("win32") == 1 then
          exe = "neocmakelsp.exe"
        end
        local mason_exe = require("util.managed_runtime").path("mason/packages/neocmakelsp/" .. exe)
        if vim.fn.executable(mason_exe) == 1 then
          return { mason_exe, "stdio" }
        end
        return { "neocmakelsp", "stdio" }
      end

      vim.lsp.config("clangd", {
        cmd = clangd_cmd,
        capabilities = capabilities,
        root_markers = { "compile_commands.json", ".clangd", "CMakeLists.txt", ".git" },
      })

      vim.lsp.config("lua_ls", {
        cmd = {
          "lua-language-server",
          "--logpath=" .. vim.fs.joinpath(vim.fn.stdpath("state"), "lua-language-server", "log"),
          "--metapath=" .. vim.fs.joinpath(vim.fn.stdpath("state"), "lua-language-server", "meta"),
        },
        capabilities = capabilities,
        root_markers = { ".luarc.json", ".luarc.jsonc", ".git" },
        settings = {
          Lua = {
            workspace = { checkThirdParty = false },
            telemetry = { enable = false },
          },
        },
      })

      vim.lsp.config("pyright", {
        capabilities = capabilities,
        root_markers = { "pyproject.toml", "setup.py", "setup.cfg", "requirements.txt", ".git" },
      })

      vim.lsp.config("rust_analyzer", {
        capabilities = capabilities,
        root_markers = { "Cargo.toml", "rust-project.json", ".git" },
        settings = {
          ["rust-analyzer"] = {
            cargo = { allFeatures = true },
            checkOnSave = true,
            check = { command = "clippy" },
          },
        },
      })

      vim.lsp.config("bashls", {
        capabilities = capabilities,
        filetypes = { "sh", "bash", "zsh" },
        root_markers = { ".git" },
      })

      vim.lsp.config("yamlls", {
        capabilities = capabilities,
        root_markers = { ".git" },
        settings = {
          yaml = {
            keyOrdering = false,
            format = { enable = true },
          },
        },
      })

      vim.lsp.config("jsonls", {
        capabilities = capabilities,
        root_markers = { ".git" },
      })

      vim.lsp.config("neocmake", {
        cmd = get_neocmake_cmd(),
        capabilities = capabilities,
        root_markers = { "CMakeLists.txt", ".git" },
      })

      vim.lsp.config("powershell_es", {
        capabilities = capabilities,
        root_markers = { ".git" },
        bundle_path = require("util.managed_runtime").path("mason/packages/powershell-editor-services"),
      })

      local enabled_servers = {
        "clangd",
        "lua_ls",
        "pyright",
        "rust_analyzer",
        "bashls",
        "yamlls",
        "jsonls",
        "neocmake",
      }
      local pses_bundle = require("util.managed_runtime").path("mason/packages/powershell-editor-services")
      if vim.fn.executable("pwsh") == 1 and vim.fn.isdirectory(pses_bundle) == 1 then
        table.insert(enabled_servers, "powershell_es")
      end
      vim.lsp.enable(enabled_servers)

      vim.api.nvim_create_autocmd("User", {
        pattern = "MasonToolsUpdateCompleted",
        callback = function()
          for _, buf in ipairs(vim.api.nvim_list_bufs()) do
            if
              vim.api.nvim_buf_is_loaded(buf)
              and vim.bo[buf].buftype == ""
              and vim.api.nvim_buf_get_name(buf) ~= ""
              and vim.bo[buf].filetype ~= ""
            then
              pcall(vim.api.nvim_buf_call, buf, function()
                vim.bo.filetype = vim.bo.filetype
              end)
            end
          end
        end,
      })

      vim.diagnostic.config({
        virtual_text = { spacing = 2, prefix = "●" },
        signs = true,
        underline = true,
        update_in_insert = false,
        severity_sort = true,
        float = { border = "rounded", source = "if_many" },
      })

      local opts = { noremap = true, silent = true }
      vim.keymap.set("n", "gD", vim.lsp.buf.declaration, opts)
      vim.keymap.set("n", "gd", vim.lsp.buf.definition, opts)
      vim.keymap.set("n", "K", vim.lsp.buf.hover, opts)
      vim.keymap.set("n", "gi", vim.lsp.buf.implementation, opts)
      vim.keymap.set("n", "gr", vim.lsp.buf.references, opts)
      vim.keymap.set("n", "<C-k>", vim.lsp.buf.signature_help, opts)
      vim.keymap.set("n", "<leader>rn", vim.lsp.buf.rename, opts)
      vim.keymap.set({ "n", "v" }, "<leader>ca", vim.lsp.buf.code_action, opts)
      local function open_diagnostic_float(_, bufnr)
        vim.diagnostic.open_float({ bufnr = bufnr, scope = "cursor", focus = false })
      end
      vim.keymap.set("n", "[d", function()
        vim.diagnostic.jump({ count = -1, on_jump = open_diagnostic_float })
      end, opts)
      vim.keymap.set("n", "]d", function()
        vim.diagnostic.jump({ count = 1, on_jump = open_diagnostic_float })
      end, opts)
      vim.keymap.set("n", "<leader>e", vim.diagnostic.open_float, opts)
    end,
  },
}
