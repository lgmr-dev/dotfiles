local treesitter_parsers = {
  "cpp",
  "cmake",
  "python",
  "rust",
  "bash",
  "zsh",
  "powershell",
  "javascript",
  "typescript",
  "tsx",
  "html",
  "css",
  "scss",
  "vue",
  "svelte",
  "astro",
  "graphql",
  "json",
  "json5",
  "yaml",
  "toml",
  "xml",
  "razor",
  "csv",
  "dockerfile",
  "hcl",
  "terraform",
  "make",
  "http",
  "sql",
  "proto",
  "prisma",
  "nix",
  "ini",
  "editorconfig",
  "git_config",
  "git_rebase",
  "gitignore",
  "ssh_config",
  "requirements",
  "fish",
  "nu",
  "just",
  "meson",
  "ninja",
  "nginx",
  "jq",
  "kdl",
  "desktop",
  "latex",
  "bibtex",
  "typst",
  "mermaid",
  "glsl",
  "wgsl",
  "ron",
  "go",
  "gomod",
  "gosum",
  "gowork",
  "c_sharp",
  "fsharp",
  "java",
  "kotlin",
  "scala",
  "php",
  "ruby",
  "perl",
  "swift",
  "zig",
  "asm",
  "nasm",
  "dart",
  "elixir",
  "erlang",
  "clojure",
  "haskell",
  "ocaml",
  "r",
  "solidity",
  "julia",
  "fortran",
  "pascal",
  "ada",
  "groovy",
  "matlab",
  "gleam",
  "qmljs",
  "bicep",
  "earthfile",
  "diff",
  "gitcommit",
}

local nvim_bundled_started_here = { "c", "vim" }

local nvim_bundled_autostarted_filetypes = { "lua", "markdown", "help", "query" }

local nvim_bundled_parsers = { "c", "lua", "markdown", "markdown_inline", "query", "vim", "vimdoc" }

if vim.fn.has("nvim-0.13") == 1 then
  table.insert(nvim_bundled_parsers, "diff")
  table.insert(nvim_bundled_started_here, "diff")
  treesitter_parsers = vim.tbl_filter(function(parser)
    return parser ~= "diff"
  end, treesitter_parsers)
end

local parser_filetype_aliases = {
  bash = { "sh" },
  bibtex = { "bib" },
  c_sharp = { "cs" },
  git_config = { "gitconfig" },
  git_rebase = { "gitrebase" },
  ini = { "dosini" },
  javascript = { "javascriptreact" },
  latex = { "plaintex", "tex" },
  powershell = { "ps1" },
  qmljs = { "qml" },
  ssh_config = { "sshconfig" },
  tsx = { "typescriptreact" },
}

local treesitter_filetypes = {}
local treesitter_filetype_set = {}

local function add_unique(list, set, value)
  if not set[value] then
    set[value] = true
    table.insert(list, value)
  end
end

local function add_treesitter_filetype(filetype)
  add_unique(treesitter_filetypes, treesitter_filetype_set, filetype)
end

for _, parser in ipairs(treesitter_parsers) do
  add_treesitter_filetype(parser)
  for _, filetype in ipairs(parser_filetype_aliases[parser] or {}) do
    add_treesitter_filetype(filetype)
  end
end
for _, filetype in ipairs(nvim_bundled_started_here) do
  add_treesitter_filetype(filetype)
end
for _, filetype in ipairs(nvim_bundled_autostarted_filetypes) do
  add_treesitter_filetype(filetype)
end

local function runtime_syntax_for_filetype(buf, filetype)
  if filetype == "" or not filetype:match("^[%w_.-]+$") then
    return nil
  end

  local current = vim.bo[buf].syntax
  if current ~= "" then
    return current
  end

  if #vim.api.nvim_get_runtime_file("syntax/" .. filetype .. ".vim", false) > 0 then
    return filetype
  end

  return nil
end

local function update_installed_parsers_for_build()
  local managed_runtime = require("util.managed_runtime")
  if managed_runtime.read_only() then
    error(managed_runtime.repair_message("parser builds require explicit synchronization"), 0)
  end
  local nvim_treesitter = require("nvim-treesitter")
  if managed_runtime.root() then
    nvim_treesitter.setup({ install_dir = managed_runtime.path("site") })
  end
  if type(nvim_treesitter.update) ~= "function" then
    error("nvim-treesitter update API is unavailable; restore the locked plugin and retry", 0)
  end

  local task = nvim_treesitter.update(nil, { max_jobs = 1, summary = true })
  if type(task) ~= "table" or type(task.wait) ~= "function" then
    error("nvim-treesitter parser update did not return a waitable task", 0)
  end
  if task:wait(900000) ~= true then
    error("nvim-treesitter parser update failed; see the parser build errors above", 0)
  end
end

return {
  {
    "nvim-treesitter/nvim-treesitter",
    branch = "main",
    build = update_installed_parsers_for_build,
    opts = { dotfiles_parsers = treesitter_parsers, dotfiles_bundled_parsers = nvim_bundled_parsers },
    cmd = { "TSInstall", "TSInstallFromGrammar", "TSUpdate", "TSUninstall", "TSLog" },
    event = { "BufReadPre", "BufNewFile" },
    config = function()
      local nvim_treesitter = require("nvim-treesitter")
      local managed_runtime = require("util.managed_runtime")
      if managed_runtime.root() then
        nvim_treesitter.setup({ install_dir = managed_runtime.path("site") })
      end
      local sync_install = vim.env.DOTFILES_TREESITTER_SYNC_INSTALL == "1"
      local read_only = managed_runtime.read_only()
      local headless = #vim.api.nvim_list_uis() == 0
      local install_requested = not read_only and (sync_install or not headless)

      local function report_install_problem(message)
        if sync_install then
          error(message)
        end
        vim.schedule(function()
          vim.notify(message, vim.log.levels.WARN)
        end)
      end

      local managed_data_root = vim.fs.normalize(managed_runtime.root() or vim.fn.stdpath("data")):gsub("/$", "")
      local managed_data_prefix = managed_data_root .. "/"
      local function checked_delete_managed(path, mode)
        local deleted, delete_error = require("util.checked_delete").managed(path, mode, managed_data_root)
        if not deleted then
          return "Tree-sitter " .. delete_error
        end
        return nil
      end

      local function report_cleanup_failures(failures)
        if #failures > 0 then
          report_install_problem(table.concat(failures, "; "))
        end
      end

      local bundled_set = {}
      for _, lang in ipairs(nvim_bundled_parsers) do
        bundled_set[lang] = true
      end
      local highlight_query_required_set = {}
      for _, lang in ipairs(treesitter_parsers) do
        highlight_query_required_set[lang] = true
      end

      local function normalized_parser_dependencies()
        local config_ok, treesitter_config = pcall(require, "nvim-treesitter.config")
        if not config_ok or type(treesitter_config.norm_languages) ~= "function" then
          return nil, "nvim-treesitter.config.norm_languages is unavailable; cannot resolve parser dependencies"
        end

        local norm_ok, normalized_or_err =
          pcall(treesitter_config.norm_languages, treesitter_parsers, { unsupported = true })
        if not norm_ok or type(normalized_or_err) ~= "table" then
          return nil, "nvim-treesitter parser dependency resolution failed: " .. tostring(normalized_or_err)
        end

        local install_parsers = {}
        local install_parser_set = {}
        for _, parser in ipairs(normalized_or_err) do
          add_unique(install_parsers, install_parser_set, parser)
        end
        return install_parsers
      end

      local function remove_incomplete_parser_installs(parser_dependencies)
        local config_ok, treesitter_config = pcall(require, "nvim-treesitter.config")
        local parsers_ok, parser_configs = pcall(require, "nvim-treesitter.parsers")
        if not config_ok or not parsers_ok or type(treesitter_config.get_install_dir) ~= "function" then
          return
        end

        local parser_dir = treesitter_config.get_install_dir("parser")
        local parser_info_dir = treesitter_config.get_install_dir("parser-info")
        local query_dir = treesitter_config.get_install_dir("queries")
        local cleanup_failures = {}
        for _, parser in ipairs(parser_dependencies or {}) do
          local parser_config = parser_configs[parser]
          local has_runtime_queries = #vim.api.nvim_get_runtime_file("queries/" .. parser, false) > 0
          if not bundled_set[parser] and parser_config and parser_config.install_info and has_runtime_queries then
            local parser_path = vim.fs.joinpath(parser_dir, parser .. ".so")
            local parser_info_path = vim.fs.joinpath(parser_info_dir, parser .. ".revision")
            local query_path = vim.fs.joinpath(query_dir, parser)
            local has_query_dir = vim.uv.fs_stat(query_path)
            local has_required_highlight_query = not highlight_query_required_set[parser]
              or vim.uv.fs_stat(vim.fs.joinpath(query_path, "highlights.scm"))
            if vim.uv.fs_stat(parser_path) and (not has_query_dir or not has_required_highlight_query) then
              for _, cleanup in ipairs({
                { parser_path },
                { parser_info_path },
                { query_path, "rf" },
              }) do
                local cleanup_error = checked_delete_managed(cleanup[1], cleanup[2])
                if cleanup_error then
                  table.insert(cleanup_failures, cleanup_error)
                end
              end
            end
          end
        end
        report_cleanup_failures(cleanup_failures)
      end

      local function purge_managed_bundled_files(pattern)
        local cleanup_failures = {}
        for _, path in ipairs(vim.api.nvim_get_runtime_file(pattern, true)) do
          local name = vim.fn.fnamemodify(path, ":t"):gsub("%.so$", ""):gsub("%.revision$", "")
          if bundled_set[name] and vim.startswith(vim.fs.normalize(path), managed_data_prefix) then
            local cleanup_error = checked_delete_managed(path)
            if cleanup_error then
              table.insert(cleanup_failures, cleanup_error)
            end
          end
        end
        report_cleanup_failures(cleanup_failures)
      end

      local function managed_query_install_dir()
        local config_ok, treesitter_config = pcall(require, "nvim-treesitter.config")
        if config_ok and type(treesitter_config.get_install_dir) == "function" then
          local dir_ok, dir = pcall(treesitter_config.get_install_dir, "queries")
          if dir_ok and type(dir) == "string" and dir ~= "" then
            return dir
          end
        end
        return managed_runtime.path("site/queries")
      end

      local function purge_managed_bundled_query_dirs()
        local query_dir = vim.fs.normalize(managed_query_install_dir())
        if not vim.startswith(query_dir .. "/", managed_data_prefix) then
          return
        end
        local cleanup_failures = {}
        for _, lang in ipairs(nvim_bundled_parsers) do
          local path = vim.fs.joinpath(query_dir, lang)
          if vim.fn.isdirectory(path) == 1 then
            local cleanup_error = checked_delete_managed(path, "rf")
            if cleanup_error then
              table.insert(cleanup_failures, cleanup_error)
            end
          end
        end
        report_cleanup_failures(cleanup_failures)
      end

      if read_only then
        local problem
        for _, lang in ipairs(nvim_bundled_parsers) do
          if
            vim.uv.fs_stat(managed_runtime.path("site/parser/" .. lang .. ".so"))
            or vim.uv.fs_stat(managed_runtime.path("site/queries/" .. lang))
          then
            problem = "unexpected bundled parser/query override: " .. lang
            break
          end
        end
        if not problem then
          for _, lang in ipairs(treesitter_parsers) do
            if
              not vim.uv.fs_stat(managed_runtime.path("site/parser/" .. lang .. ".so"))
              or #vim.treesitter.query.get_files(lang, "highlights") == 0
            then
              problem = "missing parser or highlight queries: " .. lang
              break
            end
          end
        end
        if problem then
          report_install_problem(managed_runtime.repair_message(problem))
        end
      else
        purge_managed_bundled_files("parser/*.so")
        purge_managed_bundled_files("parser-info/*.revision")
        purge_managed_bundled_query_dirs()
      end

      if install_requested and vim.fn.executable("tree-sitter") == 1 then
        if type(nvim_treesitter.install) == "function" then
          local install_opts = nil
          if sync_install then
            install_opts = { max_jobs = 1, summary = true }
          end
          local parser_dependencies, parser_dependencies_err = normalized_parser_dependencies()
          if not parser_dependencies then
            report_install_problem(
              parser_dependencies_err .. ". Run :Lazy! restore and :TSUpdate after the plugin checkout is fixed."
            )
            parser_dependencies = treesitter_parsers
          end
          remove_incomplete_parser_installs(parser_dependencies)
          local ok, task_or_err = pcall(nvim_treesitter.install, treesitter_parsers, install_opts)
          if not ok then
            report_install_problem(
              "nvim-treesitter parser auto-install failed: "
                .. tostring(task_or_err)
                .. ". Run :Lazy! restore and :TSUpdate after the toolchain is fixed."
            )
          elseif sync_install then
            if type(task_or_err) ~= "table" or type(task_or_err.wait) ~= "function" then
              report_install_problem(
                "nvim-treesitter install did not return a waitable task; cannot prove parser bootstrap"
              )
            else
              local install_ok = task_or_err:wait(900000)
              purge_managed_bundled_files("parser/*.so")
              purge_managed_bundled_files("parser-info/*.revision")
              purge_managed_bundled_query_dirs()
              if install_ok ~= true then
                report_install_problem("nvim-treesitter parser install failed; see the parser build errors above")
              end
            end
          end
        else
          report_install_problem(
            "nvim-treesitter main API is missing; run :Lazy! restore, then :TSUpdate. "
              .. "Existing parsers will still be started when available."
          )
        end
      elseif install_requested then
        report_install_problem(
          "nvim-treesitter: 'tree-sitter' CLI not found on PATH; parsers were not compiled. "
            .. "Run the dotfiles installer and choose Update/Repair for Neovim, then reopen the shell/editor "
            .. "to restore its managed PATH. Unmanaged configurations need the tree-sitter CLI on PATH before :TSUpdate."
        )
      end

      for parser, filetypes in pairs(parser_filetype_aliases) do
        vim.treesitter.language.register(parser, filetypes)
      end

      vim.api.nvim_create_autocmd("FileType", {
        group = vim.api.nvim_create_augroup("DotfilesTreesitter", { clear = true }),
        pattern = "*",
        callback = function(args)
          local filetype = vim.bo[args.buf].filetype
          local syntax = runtime_syntax_for_filetype(args.buf, filetype)
          local ok = true
          if treesitter_filetype_set[filetype] then
            ok = pcall(vim.treesitter.start, args.buf)
          end
          if syntax then
            vim.bo[args.buf].syntax = syntax
          end
          if ok and treesitter_filetype_set[filetype] then
            if type(nvim_treesitter.indentexpr) == "function" then
              vim.bo[args.buf].indentexpr = "v:lua.require'nvim-treesitter'.indentexpr()"
            end
          end
        end,
      })

      pcall(vim.api.nvim_del_user_command, "EditQuery")
    end,
  },
}
