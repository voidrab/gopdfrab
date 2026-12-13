#!/usr/bin/env bash
# Runs `gopdfrab verify` (mode pdfa) or `gopdfrab invoice verify` (mode
# invoice) for the PDF/A check action, then turns its text report into step
# outputs, annotations and a job summary.
#
# The verify report format is documented in cmd/gopdfrab/report.go: a line per
# file that starts with PASS, FAIL or ERROR and ends with the path, followed by
# indented issue lines, and a closing "summary: pass=N fail=N error=N files=N".
# The invoice report (cmd/gopdfrab/invoice.go) has the same status lines, with
# the path straight after the status, and no summary line.
#
# Environment: INPUT_MODE, INPUT_PATHS, INPUT_PROFILE, INPUT_FAIL_ON,
# INPUT_ANNOTATE, INPUT_SUMMARY, and the runner's RUNNER_TEMP, GITHUB_OUTPUT,
# GITHUB_STEP_SUMMARY. Written for bash 3.2 (macOS) and later.
set -uo pipefail

mode=${INPUT_MODE:-pdfa}
case "$mode" in
pdfa | invoice) ;;
*)
	echo "::error title=PDF/A check::mode must be pdfa or invoice, not \"$mode\""
	exit 2
	;;
esac
profile=${INPUT_PROFILE:-pdfa1b}
fail_on=${INPUT_FAIL_ON:-invalid}
case "$fail_on" in
invalid | error | never) ;;
*)
	echo "::error title=PDF/A check::fail-on must be invalid, error or never, not \"$fail_on\""
	exit 2
	;;
esac

paths=()
while IFS= read -r line || [ -n "$line" ]; do
	line=${line#"${line%%[![:space:]]*}"} # trim leading blanks
	line=${line%"${line##*[![:space:]]}"} # trim trailing blanks
	[ -n "$line" ] && paths+=("$line")
done <<<"${INPUT_PATHS:-.}"
if [ ${#paths[@]} -eq 0 ]; then
	paths=(.)
fi

report="${RUNNER_TEMP:-/tmp}/gopdfrab-report.txt"
if [ "$mode" = invoice ]; then
	# Invoices are always judged against PDF/A-3b; profile does not apply.
	gopdfrab invoice verify "${paths[@]}" >"$report" 2>&1
	code=$?
	label="E-invoice"
else
	gopdfrab verify --profile "$profile" "${paths[@]}" >"$report" 2>&1
	code=$?
	label="PDF/A $profile"
fi
cat "$report"

# Exit codes: 0 every file conforms, 1 a file does not, 2 an error (a file or
# the command line).
summary_line=$(grep -E '^summary: ' "$report" | tail -n1)
num() { echo "$summary_line" | sed -n "s/.*$1=\([0-9]*\).*/\1/p"; }
passed=$(num pass)
failed=$(num fail)
errored=$(num error)
if [ "$mode" = invoice ]; then
	# No summary line: count the status lines. Each starts the line, so an
	# issue line (always indented) is never counted.
	passed=$(grep -c '^PASS  ' "$report")
	failed=$(grep -c '^FAIL  ' "$report")
	errored=$(grep -c '^ERROR ' "$report")
	[ $((passed + failed + errored)) -gt 0 ] && summary_line=counted
fi
passed=${passed:-0}
failed=${failed:-0}
errored=${errored:-0}
if [ -z "$summary_line" ] && [ "$code" -ne 0 ]; then
	errored=1 # gopdfrab stopped before verifying anything, e.g. a bad path
fi

result=pass
[ "$failed" -gt 0 ] && result=fail
{ [ "$errored" -gt 0 ] || [ "$code" -ge 2 ]; } && result=error

{
	echo "result=$result"
	echo "passed=$passed"
	echo "failed=$failed"
	echo "errored=$errored"
	echo "report=$report"
} >>"${GITHUB_OUTPUT:-/dev/null}"

# Annotation text escapes, as the runner documents them.
escape_data() {
	local s=$1
	s=${s//'%'/'%25'}
	s=${s//$'\r'/'%0D'}
	s=${s//$'\n'/'%0A'}
	printf '%s' "$s"
}
escape_prop() {
	local s
	s=$(escape_data "$1")
	s=${s//':'/'%3A'}
	s=${s//','/'%2C'}
	printf '%s' "$s"
}

# One annotation per failing file, with its first issue lines. The runner
# shows at most 10 error annotations per step, so stop there.
if [ "${INPUT_ANNOTATE:-true}" = true ]; then
	shown=0
	status=""
	file=""
	head_line=""
	details=""
	lines=0
	code_seen=""
	flush() {
		if [ -n "$status" ] && [ "$shown" -lt 10 ]; then
			local more=""
			[ "$lines" -gt 8 ] && more=$'\n'"... and $((lines - 8)) more lines in the job log"
			echo "::error file=$(escape_prop "$file"),title=$(escape_prop "$label: $head_line")::$(escape_data "$details$more")"
			shown=$((shown + 1))
		fi
		status=""
		details=""
		lines=0
	}
	while IFS= read -r line || [ -n "$line" ]; do
		case "$line" in
		"FAIL  "*)
			flush
			status=FAIL
			rest=${line#FAIL  }
			if [ "$mode" = invoice ]; then
				# "path" alone; the title takes the first error code below.
				file=$rest
				head_line="not a valid e-invoice"
				code_seen=""
			else
				# "issues=N distinct=N  path": the path is everything after
				# the two blanks that end the counts.
				head_line="${rest%%  *}"
				file=${rest#*  }
			fi
			;;
		"ERROR "*)
			flush
			status=ERROR
			file=${line#ERROR }
			head_line="cannot be read"
			;;
		"  "*)
			if [ -n "$status" ]; then
				lines=$((lines + 1))
				if [ "$lines" -le 8 ]; then
					trimmed=${line#"${line%%[![:space:]]*}"}
					details="$details${details:+$'\n'}$trimmed"
				fi
				# Invoice issue lines read `error   <code>   "message"`: the
				# title names the first error's code.
				if [ "$mode" = invoice ] && [ "$status" = FAIL ] && [ -z "$code_seen" ]; then
					case "${line#"${line%%[![:space:]]*}"}" in
					"error "*)
						read -r _ head_line _ <<<"$line"
						code_seen=1
						;;
					esac
				fi
			fi
			;;
		*) flush ;;
		esac
	done <"$report"
	flush
fi

if [ "${INPUT_SUMMARY:-true}" = true ] && [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
	case "$result" in
	pass) icon="✅" ;;
	fail) icon="❌" ;;
	*) icon="⚠️" ;;
	esac
	{
		if [ "$mode" = invoice ]; then
			echo "## $icon E-invoice check (ZUGFeRD / Factur-X)"
			echo
			echo "| Valid | Not valid | Unreadable |"
		else
			echo "## $icon PDF/A check ($profile)"
			echo
			echo "| Conformant | Not conformant | Unreadable |"
		fi
		echo "| ---: | ---: | ---: |"
		echo "| $passed | $failed | $errored |"
		echo
		echo "<details><summary>Full report</summary>"
		echo
		echo '```text'
		# The job summary holds at most 1 MiB per step.
		head -c 400000 "$report"
		[ "$(wc -c <"$report")" -gt 400000 ] && printf '\n... cut; the job log has the full report'
		echo
		echo '```'
		echo
		echo "</details>"
		echo
		echo "Checked with [gopdfrab](https://gopdfrab.voidrab.com)."
	} >>"$GITHUB_STEP_SUMMARY"
fi

case "$fail_on" in
never) exit 0 ;;
error) [ "$result" = error ] && exit 1 ;;
invalid) [ "$result" != pass ] && exit 1 ;;
esac
exit 0
