#!/usr/bin/env bash

jq -s '
group_by(.max_read_ahead)[] |
  {
    max_read_ahead: .[0].max_read_ahead,
    max_read_ahead_label: .[0].max_read_ahead_label,
    avg_pull_s: (( [.[].pull_s | tonumber ] | add / length ) * 100 | round / 100),
    avg_create_s: (( [.[].create_s | tonumber ] | add / length ) * 100 | round / 100),
    avg_run_s: (( [.[].run_s | tonumber ] | add / length ) * 100 | round / 100),
    avg_remove_s: (( [.[].remove_s | tonumber ] | add / length) * 100 | round / 100),
    avg_total_excluding_remove_s: (( [.[].total_excluding_remove_s | tonumber ] | add / length) * 100 | round / 100),
    avg_total_s: (( [.[].total_s | tonumber ] | add / length) * 100 | round / 100)
  }
'
