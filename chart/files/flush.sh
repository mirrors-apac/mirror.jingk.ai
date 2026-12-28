unsent() {
  cat /proc/net/tcp /proc/net/tcp6 2>/dev/null | awk '$2 ~ /:1F90$/ && $5 !~ /^00000000:/ {found = 1} END {exit !found}'
}

flush() {
  while unsent; do
    sleep 1
  done
  exit 0
}

trap flush TERM
while :; do
  sleep 3600 &
  wait $!
done
