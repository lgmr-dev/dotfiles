typeset -U path PATH

_dotfiles_locale=""
if command -v locale >/dev/null 2>&1; then
  if locale -a 2>/dev/null | grep -qxE 'en_US\.(UTF-8|utf8)'; then
    _dotfiles_locale="en_US.UTF-8"
  elif locale -a 2>/dev/null | grep -qxE 'C\.(UTF-8|utf8)'; then
    _dotfiles_locale="C.UTF-8"
  fi
fi
if [[ -n "$_dotfiles_locale" ]]; then
  export LANG="$_dotfiles_locale"
  export LC_ALL="$_dotfiles_locale"
  export LANGUAGE="$_dotfiles_locale"
  export LC_MESSAGES="$_dotfiles_locale"
fi
unset _dotfiles_locale

HISTFILE="${HOME}/.zsh_history"
HISTSIZE=50000
SAVEHIST=50000
setopt SHARE_HISTORY HIST_IGNORE_DUPS HIST_IGNORE_ALL_DUPS HIST_REDUCE_BLANKS \
       HIST_IGNORE_SPACE HIST_VERIFY EXTENDED_HISTORY

bindkey -v

KEYTIMEOUT="${DOTFILES_KEYTIMEOUT:-5}"

_dotfiles_vi_cursor_shape() {
  case "${KEYMAP:-main}" in
    vicmd) print -n '\e[2 q' ;;
    *)     print -n '\e[6 q' ;;
  esac
}
autoload -Uz add-zle-hook-widget
zle -N _dotfiles_vi_cursor_shape
add-zle-hook-widget keymap-select _dotfiles_vi_cursor_shape
add-zle-hook-widget line-init     _dotfiles_vi_cursor_shape

_dotfiles_source_first_readable() {
  local plugin
  for plugin in "$@"; do
    if [[ -r "$plugin" ]]; then
      source "$plugin"
      return 0
    fi
  done
  return 1
}



autoload -Uz compinit
mkdir -p "${HOME}/.cache"
_zcompdump="${HOME}/.cache/zcompdump-${ZSH_VERSION}"
if eval '[[ -n "$_zcompdump"(#qN.mh+24) ]]'; then
  compinit -d "$_zcompdump"
else
  compinit -C -d "$_zcompdump"
fi
unset _zcompdump
zmodload -i zsh/complist
zstyle ':completion:*' matcher-list 'm:{a-zA-Z}={A-Za-z}'
zstyle ':completion:*' list-colors "${(s.:.)LS_COLORS}"
zstyle ':completion:*:descriptions' format '[%d]'

if command -v fzf >/dev/null 2>&1; then
  zstyle ':completion:*' menu no
  zstyle ':fzf-tab:*' switch-group '<' '>'
  zstyle ':fzf-tab:*' fzf-min-height 15
  zstyle ':fzf-tab:*' fzf-flags --color=hl:#f6c177,hl+:#f6c177
  zstyle ':fzf-tab:complete:cd:*' fzf-preview 'ls -1p -- "$realpath" 2>/dev/null'
  if ! _dotfiles_source_first_readable \
      "$__DOTFILES_FZF_TAB"; then
    zstyle ':completion:*' menu select
    bindkey '^I' menu-select
    bindkey -M vicmd '^I' menu-select
  fi
else
  zstyle ':completion:*' menu select
  bindkey '^I' menu-select
  bindkey -M vicmd '^I' menu-select
fi

ZSH_AUTOSUGGEST_STRATEGY=(history completion)
ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE='fg=#908caa'
ZSH_AUTOSUGGEST_MANUAL_REBIND=1
_dotfiles_source_first_readable \
  "$__DOTFILES_AUTOSUGGESTIONS"

autoload -Uz up-line-or-beginning-search down-line-or-beginning-search
zle -N up-line-or-beginning-search
zle -N down-line-or-beginning-search
bindkey -M viins '^[[A' up-line-or-beginning-search
bindkey -M viins '^[[B' down-line-or-beginning-search
bindkey -M vicmd '^[[A' up-line-or-beginning-search
bindkey -M vicmd '^[[B' down-line-or-beginning-search

for _dotfiles_keymap in viins vicmd; do
  bindkey -M "$_dotfiles_keymap" '^A' beginning-of-line
  bindkey -M "$_dotfiles_keymap" '^E' end-of-line
  bindkey -M "$_dotfiles_keymap" '^U' backward-kill-line
  bindkey -M "$_dotfiles_keymap" '^[b' backward-word
  bindkey -M "$_dotfiles_keymap" '^[f' emacs-forward-word
  bindkey -M "$_dotfiles_keymap" '^[[1;3D' backward-word
  bindkey -M "$_dotfiles_keymap" '^[[1;3C' emacs-forward-word
  bindkey -M "$_dotfiles_keymap" '^[^?' backward-kill-word
  bindkey -M "$_dotfiles_keymap" '^[[3;3~' kill-word
  bindkey -M "$_dotfiles_keymap" '^[[3~' delete-char
  bindkey -M "$_dotfiles_keymap" '^[[H' beginning-of-line
  bindkey -M "$_dotfiles_keymap" '^[[1~' beginning-of-line
  bindkey -M "$_dotfiles_keymap" '^[[F' end-of-line
  bindkey -M "$_dotfiles_keymap" '^[[4~' end-of-line
done
unset _dotfiles_keymap

bindkey -M viins '^R' history-incremental-search-backward
bindkey -M vicmd '^R' history-incremental-search-backward

unset __DOTFILES_FZF_TAB __DOTFILES_AUTOSUGGESTIONS
unfunction _dotfiles_source_first_readable 2>/dev/null || true

