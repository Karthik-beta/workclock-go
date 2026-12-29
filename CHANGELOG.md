# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
The version is that of the workclock C library the module carries.

## [0.6.0] - Unreleased

First release, with the C libraries of
[workclock 0.6.0](https://github.com/Karthik-beta/workclock/releases/tag/v0.6.0).

### Added

- `ParseSchedule` builds a schedule from a schedule-v1 document, including
  combined schedules, and `ExpandHolidays` expands recurring holidays.
- Working time between two instants, adding and subtracting it, periods,
  opening status and changes, and business days.
- Durations are exact to the nanosecond.
- Linux x86_64 and arm64, macOS arm64 and Windows x86_64.
