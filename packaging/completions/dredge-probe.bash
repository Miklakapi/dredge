# dredge-probe completion, loaded automatically by bash-completion.
_dredge_probe()
{
    local cur prev words cword
    _init_completion || return

    local options=
    if [[ $cur == -* ]]; then
        options='--version --help'
    elif (( cword == 1 )); then
        options='set-key scan'
    fi

    COMPREPLY=( $(compgen -W "$options" -- "$cur") )
}

complete -F _dredge_probe dredge-probe
