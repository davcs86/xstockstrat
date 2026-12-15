Feature: fix-warm-pool-logs (bug fix)
  Regression guard for docs/reports/2026-12-15-warm-pool-rss-zero-on-gvisor-defect.md.

  @AC-1 @regression
  Scenario: a ready child on a runtime without RssAnon/RssShmem logs its VmRSS
    Given the ready child's /proc status has "VmRSS: 51200 kB" and no RssAnon or RssShmem line
    When the warm pool logs the child as ready
    Then the line reports rss_bytes=52428800 and rss_source=VmRSS

  @AC-2 @regression
  Scenario: a ready child on Linux keeps the anonymous-plus-shmem figure
    Given the ready child's /proc status has RssAnon, RssShmem and VmRSS lines
    When the warm pool logs the child as ready
    Then rss_bytes is RssAnon + RssShmem and rss_source=RssAnon+RssShmem
