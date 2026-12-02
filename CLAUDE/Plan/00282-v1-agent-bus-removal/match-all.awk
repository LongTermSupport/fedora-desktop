# Prints each match of the extended regexp in the awk variable re, one per line. awk exits 0
# when nothing matches, where grep exits 1, so a leg fails only when the command really fails.
{
    s = $0
    while (match(s, re)) {
        print substr(s, RSTART, RLENGTH)
        s = substr(s, RSTART + RLENGTH)
    }
}
