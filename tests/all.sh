#!/bin/bash
# Run every test script, and fail if any of them fails
cd "$(dirname "$0")/.." || exit 1
bad=0
for t in status check create patch head finish; do
	bash "tests/$t.sh" || bad=1
done
[ "$bad" -eq 0 ] && echo "EVERYTHING PASSED" || echo "SOMETHING FAILED, see FAIL above"
exit $bad
