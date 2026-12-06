#!/bin/sh
# NAME
#        rulesets.sh — report where the repository's live rulesets differ from their files
#
# SYNOPSIS
#        .github/rulesets/rulesets.sh check
#
# DESCRIPTION
#        check fails where a live ruleset is missing or differs from the JSON file of this
#        folder that defines it. It changes nothing: an admin changes the rulesets in the
#        settings of the repository.
#
# SEE ALSO
#        .github/workflows/rulesets.yaml, main.json
set -eu

repo="${GITHUB_REPOSITORY:-agentic-software-engineers/mosaic}"
dir="$(dirname "$0")"

# drift prints how a live ruleset differs from its file: every value of the file must equal the live one, while the
# live ruleset may hold fields the file leaves out, such as its id. Rules compare by type, and a live rule the file
# lacks is a difference too. The bypass actors compare where the API shows them, which it does to admins alone.
drift() {
	jq -rn --argjson want "$1" --argjson live "$2" '
		def diff($path; $w; $l):
			if ($w | type) == "object" then
				$w | keys[] as $k | diff("\($path).\($k)"; $w[$k]; ($l // {})[$k])
			elif ($w | type) == "array" then
				if ($l | type) != "array" or ($w | length) != ($l | length) then "\($path): \($w) in the file, \($l) live"
				else range($w | length) as $i | diff("\($path)[\($i)]"; $w[$i]; $l[$i]) end
			elif $w != $l then "\($path): \($w) in the file, \($l) live"
			else empty end;
		($want | del(.rules, .bypass_actors)) as $top | diff(""; $top; $live),
		(if $live.bypass_actors == null then empty else diff(".bypass_actors"; $want.bypass_actors; $live.bypass_actors) end),
		(($live.rules // []) | map({(.type): .}) | add // {}) as $byType |
		($want.rules[] | if $byType[.type] == null then ".rules.\(.type): in the file, not live" else diff(".rules.\(.type)"; .; $byType[.type]) end),
		(($live.rules // [])[] | select(.type as $t | $want.rules | map(.type) | index($t) | not)
			| ".rules.\(.type): live, not in the file")'
}

# ruleset_id prints the id of the repository's own ruleset of the name given, empty where it lacks one.
ruleset_id() {
	gh api "repos/$repo/rulesets?includes_parents=false&per_page=100" --jq ".[] | select(.name == \"$1\") | .id"
}

# check names every ruleset that is missing or differs from its file, and fails where one does.
check() {
	failed=0
	# Check every ruleset this folder defines
	for file in "$dir"/*.json; do
		name="$(jq -r .name "$file")"
		rid="$(ruleset_id "$name")"
		# Name a ruleset the repository lacks
		if [ -z "$rid" ]; then
			echo "::error file=$file::$repo has no ruleset named \"$name\". An admin creates it in the settings of the repository."
			failed=1
			continue
		fi
		diffs="$(drift "$(cat "$file")" "$(gh api "repos/$repo/rulesets/$rid")")"
		# Name every difference of a ruleset that drifted from its file
		if [ -n "$diffs" ]; then
			echo "::error file=$file::The ruleset \"$name\" ($rid) differs from $file. Change the settings to match the file, or the file to match the settings:%0A$(printf '%s' "$diffs" | sed ':a;N;$!ba;s/\n/%0A/g')"
			failed=1
		else
			echo "The ruleset \"$name\" ($rid) matches $file."
		fi
	done
	return "$failed"
}

# Run the command asked for
case "${1:-}" in
check) check ;;
*)
	echo "usage: .github/rulesets/rulesets.sh check" >&2
	exit 2
	;;
esac
