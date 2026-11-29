# Shared by component architecture checks. Each component owns its rules.
architecture_check=$(basename "$0" .sh)
fail=0

# No matches is a successful scan. Input and regex errors are failures.
matches() {
    rg "$@" || [[ $? == 1 ]]
}

check_output() {
    local description=$1 expected=$2 actual
    shift 2
    if ! actual=$("$@"); then
        printf '%s: could not check %s\n' "$architecture_check" "$description" >&2
        fail=1
    elif [[ "$actual" != "$expected" ]]; then
        printf '%s: %s\nexpected:\n%s\nactual:\n%s\n' "$architecture_check" "$description" "$expected" "$actual" >&2
        fail=1
    fi
}

check_empty() {
    local description=$1
    shift
    check_output "$description" "" "$@"
}

directories() {
    find "$1" -mindepth 1 -maxdepth 1 -type d | sort
}

# Empty directories are not Git objects. Inventory package trees by source.
source_children() {
    rg --files "$1" -g '*.go' | awk -v root="$1/" '
        index($0, root) == 1 {
            path = substr($0, length(root) + 1)
            if (index(path, "/")) {
                split(path, components, "/")
                print root components[1]
            }
        }' | sort -u
}

finish_checks() {
    if [[ "$fail" != 0 ]]; then
        return 1
    fi
    printf '%s: architecture boundaries clean\n' "$architecture_check"
}
