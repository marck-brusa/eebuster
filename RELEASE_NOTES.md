# Release notes

## 1.0.0-rc25

- **The testbench sends charging summaries (EV Charging Summary, EVCS scenario 1).** It
  announces EVCS as energy broker (actor `CEM`, the same entity as the energy guard). On a
  station that offers the use case it subscribes and binds to the station's Bill feature and
  reads the bill descriptions, constraints and bills. `GET /api/v1/evcs/{ski}` reads them
  back; `PUT /api/v1/evcs/{ski}/summary` writes a summary: total energy in Wh, total cost and
  currency, the self-produced shares of energy and cost, the grid's as the rest, and
  optionally the session length. It goes to the bill the station asks a summary for
  (`updateRequired`), or else its first writable one, or the `bill_id` given. A station that
  asks for a summary shows up as the event `cem-evcs-DataUpdateBillUpdateRequired` and as a
  toast on the dashboard. Before, the testbench only checked that a station advertises EVCS;
  a station waiting for a summary never received one. The summary goes out as a partial
  write when the station allows one and already holds the bill, else as the full bill list.
- **CEVC power limitation curves can be read back, and the dashboard can send them.**
  `GET /api/v1/cevc/{ski}/power-limits` reports the vehicle's constraints series: series id,
  writable flag, slot count limits, and each slot's duration and maximum power. The new CEVC
  card on the Use cases page edits a curve slot by slot and sends it.
- **Writes report the device's own answer.** The answers to the CEVC curve and the EVCS
  summary carry `device_result`: `accepted`, `rejected` with the device's `error_number` and
  `description`, or `no_answer` after 3 s. `accepted: true` still only says that the write was
  sent.
- New test cases `evcs-scenario-1-charging-summary` (EVCS-001 to EVCS-006) and
  `cevc-scenario-2-power-limits` (CEVC-007, CEVC-017), both writing and reading back. The
  built-in simulated station now offers EVCS with one bill, so the summary runs without
  hardware; the CEVC curve still needs a real vehicle.
- A request the specification rules out is refused with `400 bad_request` before anything is
  sent: a negative energy or cost, a share outside 0–100 %, a malformed currency, or no
  writable bill to choose.
- New stack capabilities `evcs.read`, `evcs.write` and `cevc.read`.

## 1.0.0-rc24

- **The EEBUS stack moves to the eebus-go v0.8.0, ship-go v0.7.0 and spine-go v0.8.0
  releases** (from development snapshots of September). What a device sees changes:
  - The testbench's client side is one Generic client feature per entity instead of one
    client feature per feature type (SPINE IG 3.4). A device that accepted bindings and
    subscriptions only from a typed client feature of the same type now sees a Generic one.
  - A write goes out only to a function the device declares writable. A write to a function the
    device does not declare writable is not sent: the API answers `422 function_not_writable`
    with the `feature` and `function`, and a scenario step that makes it fails with that reason
    instead of a bare `502 peer_rpc_error`.
  - Per-phase measurements are reported for the phase the device names (`acMeasuredPhases`),
    no longer in the order of its measurement list.
  - mDNS uses zeroconf v3, with the Avahi deadlock, stale announcement and reconnect backoff
    fixes of ship-go 0.7.0; remote device state is dropped when SHIP replaces a connection.
- The per-phase fields of the REST API keep their shape: arrays in the order of phases a, b
  and c (`power_per_phase_w`, `current_per_phase_a`, `voltage_per_phase_v` of MPC and MGCP,
  the EV's per-phase current and power, and the OPEV and OSCEV current constraints).
  Phase-to-phase voltages are not part of `voltage_per_phase_v`.
- **Per-phase values name their phase.** An array lists the phases present without naming
  them, so a vehicle charging on phases b and c read as phases a and b, and the dashboard drew
  it on L1 and L2. Each per-phase array of MPC, MGCP, the EV and the energy history now comes
  with a `*_by_phase_*` object keyed by phase name (`power_by_phase_w`, `current_by_phase_a`,
  `voltage_by_phase_v`, `ev_current_by_phase_a`, `ev_power_by_phase_w`), which also carries
  phase-to-phase voltages (`ab`, `bc`, `ac`) and the EV's combined value as `abc`. The dashboard's
  phase chart and tooltip place each value on its own phase.
- Building from source needs Go 1.25. Both vendor patches (static-mode mDNS injection, SHIP TLS
  1.2 on P-256) apply unchanged.

## 1.0.0-rc23

- **The conformance check reports entries that leave out a mandatory element** (new rule
  `missing-element`, severity error). A device can publish a list entry carrying its
  identifiers and nothing else: well-formed JSON, so no structural rule fired, yet a receiver
  that validates the element rules of the SPINE Resource Specification rejects the whole
  message. Checked in replies, notifications and writes without a filter:
  `electricalConnectionPermittedValueSetListData` (a permitted value set in every entry,
  Table 58), `electricalConnectionCharacteristicListData` (context, type and value, Table 59),
  `measurementListData` (a value, or `valueState` error), `deviceConfigurationKeyValueListData`
  (a value, Table 38), `loadControlLimitListData` (a value while the limit is active) and
  `deviceDiagnosisHeartbeatData` (at least one element), the empty reply of a device that is
  read before its first heartbeat. Elements the specification only recommends, such as
  `commodityType` in a measurement description, are not required. A run that sees such a
  message fails its wire-conformance check.

## 1.0.0-rc22

- **SHIP connections use TLS 1.2 on P-256 only (SHIP 9, 9.1).** The testbench offered TLS 1.3
  and the X25519 curve on its incoming and outgoing connections, so a device that supports them
  was connected over TLS 1.3, or over TLS 1.2 on X25519, neither of which SHIP defines. Both
  sides now offer and accept only TLS 1.2, the two SHIP cipher suites and P-256. A device that
  accepts only TLS 1.3 now fails the handshake instead of connecting.

## 1.0.0-rc21

- **A device that re-issues its certificate is reconnected when we dial it, too.** A device that
  writes a new certificate over its unchanged key, as an unprovisioned development board does at
  every boot, was refused on every dial with `fingerprint mismatch` until the testbench was
  restarted. The cached certificate is now cleared and the peer re-registered, as was already
  done for a conflict on an incoming connection; a configured address pin is applied again.

## 1.0.0-rc20

- **Device parameter `measurement_tolerance_percent`** (default 5): how far the power read over
  MPC may lie above a limit the device follows. `lpc-failsafe-on-heartbeat-loss` compared the
  power with the failsafe limit exactly, so a device that turns a power limit into a current at
  nominal voltage failed by a few watts whenever the grid ran above 230 V. It now applies the
  tolerance, and `lpc-limit-obeyed`, `lpc-limit-below-device-minimum` and
  `lpc-precedence-over-opev` take theirs from the parameter instead of a fixed 5 %.
  `less_or_equal_larger_of` accepts `{bounds: [...], tolerance_percent: ...}` besides a list.

## 1.0.0-rc19

- **`lpc-limit-below-device-minimum` accepts the device's lowest consumption while charging.**
  The power must come down to the limit or to `minimum_power_w`, whichever is larger, as in
  `lpc-failsafe-on-heartbeat-loss`. It expected a pause before, which a device whose vehicle
  cannot be paused by the charging station never reaches.
- **The value-magnitude check keeps declared units per feature.** A `measurementId` is unique
  within its feature, not within the device: a station's EVSE reporting its total power as
  measurement 1 in W and its EV entity a phase current as measurement 1 in A had every MPC
  notification flagged as 10450 A. Units are now looked up for the feature that declared them.

## 1.0.0-rc18

- **The new LPC test cases write a limit without a duration.** A write that leaves the
  duration out keeps the one the device holds, and after `lpc-limit-expiry` that is an expired
  one: `lpc-limit-obeyed` sent a limit the device dropped at once. `lpc-limit-obeyed`,
  `lpc-limit-below-device-minimum` and `lpc-precedence-over-opev` now send `delete_duration`.

## 1.0.0-rc17

Three new LPC test cases measure what a device does with a limit, not only that it stores it.
Their source is the § 14a EnWG decision of the Bundesnetzagentur, BK6-22-300 Anlage 1, now a
citable guideline (`guidelines: {bk6-22-300: [...]}`, `-guideline bk6-22-300`).

- **`lpc-limit-obeyed`** (new): while a vehicle charges above 5 kW, a 4.2 kW limit must bring the
  power read over MPC down to it, within 5 %, in 60 s, and the vehicle keeps charging. The step
  duration records how long the device took (LPC-TS-035; BK6-22-300 4.2, 4.5.1).
- **`lpc-limit-below-device-minimum`** (new): a 1 kW limit, below the power a charger holds while
  charging, must bring the power down to 1 kW: the next lower value a device can reach is a
  pause (LPC-TS-035/3; BK6-22-300 4.6). The device parameter `minimum_power_w` is not applied.
- **`lpc-precedence-over-opev`** (new): a 16 A OPEV obligation and a 4.2 kW limit together must
  bring the power down to 4.2 kW (LPC-TS-035; BK6-22-300 4.6).

## 1.0.0-rc16

Test cases for what a VDE FNN control box (Lastenheft Steuerbox V1.5, Annex A) does and
relies on: the box that a German grid operator puts behind the smart meter gateway to limit a
controllable consumer over EEBUS. It is the Energy Guard of LPC and LPP, the role the testbench
plays.

- **Heartbeat every 60 s.** `lpc-heartbeat-60s-interval` sends the testbench's heartbeat every
  60 s with a 60 s timeout, as the box does (EEBUS_013), instead of every 2 s, and requires the
  device to stay out of its failsafe state: failsafe limits written 45 s after a heartbeat,
  with no limit write before them, must be read back. `PUT /api/v1/heartbeat` sets the
  interval and the announced timeout; `GET /api/v1/heartbeat` reports them.
- **Reconnection after a lost connection.** `lpc-reconnect-after-connection-loss` stops the
  testbench's stack for 125 s, so the device enters its failsafe state, then requires it to
  reconnect, subscribe to the heartbeat again and accept a limit and failsafe values, the
  sequence the box sends after every connection setup (ATC_COM_PT_CSTransition9_001;
  EEBUS_008, EEBUS_023, EEBUS_037). Test cases marked `interrupts_connection` are left out of
  the run's connection and heartbeat checks.
- **One instance per use case.** `common-use-case-instances` requires LPC, LPP, MPC and MGCP
  each on at most one entity: the box marks the values of a use case offered more than once
  invalid (EEBUS_072, 073, 087, 088). New step verb `use_case_instances`.
- **Test cases cite the guideline.** A spec block takes `guidelines: {vde-fnn-steuerbox:
  [EEBUS_013]}`; the catalog holds the section of every requirement id of chapter 10 and
  Annex A. Nineteen existing LPC, LPP, MPC and MGCP test cases cite the requirements they also
  check. Reports show the guideline, its sections and the requirement ids; the CSV and the
  workbook gain a `guideline_requirements` column. `run-all -guideline vde-fnn-steuerbox`
  and the run selection field `guidelines` run them; the test runner's filter offers *Test
  cases citing VDE FNN*, and a use case's check box selects only the test cases shown.
- CI runs the VDE FNN selection, long-running test cases included, against the simulator
  (informational).

Also in this release, after the rc15 tag:

- **Failsafe on heartbeat loss** reads the power from 125 s instead of 100 s, writes its
  distinctive limit over 120 s after the last heartbeat, and at the end restarts the heartbeat
  and releases the limit, so the device leaves its failsafe state instead of holding it
  through the following test cases.
- **Device parameter `paused_current_a`** (default 0.5 A): the current per phase a vehicle may
  still draw after the OPEV 0 A pause signal, for a device that holds a minimum current
  instead of pausing. `opev-heartbeat-loss` and `opev-error-state` skip unless the vehicle
  draws 11 A on L1 before the 10 A obligation, 7 A for the 6 A one.
- **Faster runs.** `lpc-heartbeat-continuity` judges the latest five device heartbeats on the
  trace with the new verb `device_heartbeats` instead of waiting for five new ones, and is no
  longer long-running. `lpc-no-write-before-heartbeat` is merged into
  `lpc-failsafe-on-heartbeat-loss`, so both checks share one heartbeat-free window. The OPEV
  current tests poll for the vehicle's recovery (`skip_unless` takes a `timeout`) instead of
  waiting 30 s. A complete run with the long-running test cases on the rig took 12.6 min.
- **`opev-asymmetric`** checks the per-phase limits read back, not the current per phase: a
  vehicle without asymmetric charging may apply the lowest limit to every phase.

## 1.0.0-rc15

Found while testing a wireless charger on a rig with a real power stage, which publishes its
measurements every 15 s and holds a configured minimum current per phase while it charges.

- **SPINE's answer time.** LPC and LPP write tests wait up to 10 s for the device's answer,
  SPINE's defaultMaxResponseDelay (SPINE TS 5.2.5.3), instead of 5 s.
- **Failsafe on heartbeat loss** reads the power from 100 s until 160 s after the heartbeat
  stops instead of once at 130 s: a device that publishes every 15 s could still show the
  power from before its failsafe state. The new device parameter `minimum_power_w` (default 0)
  declares a power a device holds under any lower limit while it charges; the test accepts
  the larger of the failsafe limit and it (assertion `less_or_equal_larger_of`).
- **OPEV current tests wait for fresh measurements**: 45 s for the 6 A and 0 A steps of
  `opev-limit-obeyed`; `opev-heartbeat-loss` and `opev-error-state` take a reading under the
  obligation before the event and read 20 s after it. Each waits 30 s for the vehicle to
  recover from the test case before it, and skips when the vehicle draws too little current
  to show a reaction.
- **No pass on 0 A.** `evcem-scenario-1-current` requires more than 0.5 A on L1 while the
  vehicle charges. A station reporting 0 A on every phase during a session passed it, and
  the OPEV current tests, before.

## 1.0.0-rc14

- **Test runs with reports.** A run executes a selection of test cases against one device and
  records it: the testbench and its stack versions, the device (SKI, SHIP id, addresses,
  manufacturer data and software revision of every entity, advertised use cases and
  scenarios), the vehicles, the device parameters, the conditions before and after, every
  request and response, every compared value, and the conformance findings and use-case events
  of each step. The headline reads "20 test cases: 19 passed, 1 failed, 0 skipped."
- **Five formats from one record**: a self-contained HTML report (filters, search, expand;
  prints to PDF with every section open and a page header), JSON, JUnit XML with the run's
  identification as properties, CSV of test cases and of steps, and an Excel workbook. The HTML
  embeds the JSON; `eebus-testbench report` renders any format again from either.
- **Runs are stored** in `<data-dir>/reports/` after every test case, so an interrupted run
  still leaves a report, and a finished run writes its HTML report next to the JSON. The Test
  runner shows the folder -- as Windows sees it when the testbench runs in WSL -- with **Open
  folder** and, per report, **Show in folder**; the list is the folder's content, nothing
  else. `POST /api/v1/runs` starts one; `/runs/{id}/report.html` and the other
  formats render it; `/runs/{id}/cancel` stops after the current step. One run at a time.
- **Test runner grouped by use case.** Check boxes per test case and per use case, a use-case
  filter, search, **Run selected** and **Run use case**, long-running test cases on request,
  tester and notes for the report, a run panel with progress and downloads, and previous runs.
- **The library cites the specifications.** Every test case has a `spec:` block with the use
  case, scenario, requirement ids and, for LPC, LPP, MPC and MGCP, the abstract test case of the
  EEBUS High-Level Test Specification. 56 new test cases: a `*-scenarios-advertised` check per
  use case against the mandatory scenarios of its specification, LPC limit and failsafe value
  sets, heartbeat continuity and failsafe on heartbeat loss, one test case per scenario for MPC,
  MGCP, EVCC, EVSECC, EVCEM, EVSOC, VAPD and VABD, OSCEV recommendations, cleanup test cases
  that leave the device neutral, and placeholders for criteria that need a device probe.
  `mpc-electrical-quality` was split into the MPC scenario 3, 4 and 5 test cases.
- **Skips say why**: use case or optional scenario not advertised, no vehicle or charging
  session, missing device parameter, testbench capability missing, phases not declared, not
  verifiable on the wire, not run.
- **Run-level checks**: wire conformance over the whole run, connection stability, vehicle
  stability, and the device's LPC heartbeat: the longest time between its heartbeat frames,
  measured from the trace, against the timeout it announces. A run shorter than that timeout
  with no heartbeat yet skips the check rather than failing it.
- **Device parameters** per peer in `eebus.yaml` (`parameters:`), referenced as
  `{params.limits_w.0}`; absent ones are derived from the announced nominal maximum, and the
  report says which.
- **Scenario format**: `finally:` steps that always run once the steps started, `for_each`,
  `capture`, `scenarios_advertised`, `conformance`, `wait_for` (repeat an assertion until it
  holds, for values a device publishes on its own schedule), the assertions `between`, `each_between`, `each_matches`,
  `one_of`, `any_not_null`, `each_not_null`, `some_not_null` and `length_at_least`, and
  `requires.scenarios`, `vehicle`, `charging` and `parameters`. `expect_event` counts events
  published after the previous step began. CI validates every scenario file against the
  use-case tables.
- **New reads**: `GET /peers/{ski}/manufacturer` (device classification of every entity, read
  from the device) and `GET /evsoc/{ski}` (state of charge, capacity, state of health and
  range with their measurement descriptions). `/version` adds the stack module versions, Go
  version, host and platform; `/trace?raw=1` keeps the payloads.
- `conformance-window` no longer clears the trace; it checks the frames of its own window.
- The simulated vehicle publishes `valueSource` on its measurements, as EVCEM and EVSOC require,
  and an identification for EVCC scenario 4.
- **EV Charging Summary** (`evChargingSummary`, EVCS) is in the use-case catalog with its
  scenario check.
- LPC and OPEV write test cases start the energy guard heartbeat first: a device evaluates writes
  only after it. `lpc-heartbeat-timeout` waits up to 70 s for the device's first heartbeat.
- CI runs the read-only selection against the simulator and keeps the reports as an artifact.
- **OPEV end to end.** `opev-limit-descriptions` judges the vehicle's limit descriptions
  against the use case's content tables (one obligation per phase a, b and c, linked to a
  current measurement, in ampere with scope overloadProtection; a combined "abc" limit only in
  addition; permitted-value entries with a usable range; asymmetric charging needs a limit on
  every phase), `opev-guard-subscription` requires the vehicle to subscribe to the Energy
  Guard's heartbeat and operating state, `opev-limit-obeyed` requires the measured charging
  current to follow a 6 A obligation and the 0 A pause, and `opev-heartbeat-loss` and
  `opev-error-state` now verify on the wire that the vehicle stays within the last obligation
  after the guard disappears or fails. The OPEV and OSCEV reads list the `descriptions`; the
  new `GET /peers/{ski}/subscriptions` lists what the peer subscribed to on our side. New step
  verbs `limit_descriptions` and `skip_unless` (skip a test case when a value the specification
  leaves optional is absent).
- **Wire frames in the report.** The dashboard embeds the run's frames by default (CLI:
  `-include-frames`); the HTML report lists them per test case with time, direction, function,
  classifier, size and findings, each payload one click away, and `/runs/{id}/frames.log` (CLI:
  `-frames-log`) writes them in the EEBus Hub format EEBusTracer imports. `GET /runs/{id}`
  leaves the frames out unless `?frames=1`.
- **The simulated vehicle implements OPEV scenarios 2 and 3**: it subscribes to the Energy
  Guard's DeviceDiagnosis, falls to its minimum current once the heartbeat has stayed away for
  more than 4 s or the guard announces a failure, and follows the limits again when the guard
  is back. The simulated station holds its failsafe consumption limit once the guard's
  heartbeat has stayed away for more than twice the announced timeout and evaluates limit
  writes only with a heartbeat (LPC-TS-036); it refuses a negative limit, a negative failsafe
  limit and a failsafe duration outside 2 h to 24 h. `charge_speedup` defaults to 1, so the
  vehicle keeps charging through a long run.
- **Verdicts scoped to the device.** The wire-conformance check, the `conformance` step and the
  per-step findings consider only frames the device sent; `expect_event` only events from the
  scenario's peer. A configured peer in a reconnect gets the leading `wait_connected` timeout
  to appear before the test case fails. The wire is sampled every 10 s during a test case, and
  a check whose frames overran the trace window skips instead of judging. The vehicle check
  compares vehicles by entity, so an identification arriving after the start is no change; the
  heartbeat check's window starts where collection started.
- **Test runner groups collapse**: a toggle per use case, **Collapse all** and **Expand all**;
  use cases the device does not advertise start collapsed, choices are remembered per browser.
- Reports whose file cannot be written stay available from memory; report files named like a
  browser's duplicate download ("… (1).html") are listed; CSV cells that look like formulas are
  neutralised; `POST /reports/open` refuses cross-site requests; run text that spells a
  placeholder name no longer breaks the HTML report.
- The scenario library was checked against the use-case specifications twice, by independent
  reviews, with every disagreement settled against the specification text: corrected
  requirement ids, tables, thresholds and preconditions, new LPC, LPP and MPC test cases, and
  the removed duplicates. VAPD yield and VABD discharge energy are negative under the load
  convention the scenarios prescribe; the EVCEM and MGCP energy tests reject negative values;
  battery, PV, OHPCF and OSCEV reads must carry data; the EVCC identification must be eui48 or
  eui64 in the MAC format of EVCC Table 8.
- **OSCEV**: `oscev-limit-descriptions` judges the recommendation descriptions against OSCEV
  Tables 6, 8 and 9, `oscev-guard-subscription` requires the vehicle's subscription to the
  CEM's heartbeat and operating state, `oscev-cleanup` restores both. The simulated vehicle
  advertises OSCEV, charges with a recommended current while it trusts the CEM, and publishes
  its identification in the specified format.
- New assertion `each_matches` (every element matches a regular expression). CI rejects a
  `{name}` in a step argument that the runner cannot resolve.

## 1.0.0-rc13

- **EEBusTracer sees the whole session.** A tracer that attaches to the live feed mid-session
  first gets the most recent 5000 frames (connection setup, discovery, the initial reads), then
  the live stream. Before, a late tracer saw little more than heartbeats.
- **Dashboard reads go to the device.** LPC limit and failsafe, MPC and OPEV/OSCEV reads request
  the data from the device and wait up to 3 s for the reply, so they show in a tracer and never
  report a stale value; without a reply in time the local copy is shown as before.
- **EV values of a combined-phase device.** The EV tile, EV current and EV power stayed empty
  for a device that measures one combined phase; they now show its values.
- **Missing values show as missing.** Grid, PV and battery tiles printed 0 W for values the
  device does not report, and the power chart drew them as flat 0 W lines; both now show a
  dash or nothing. The lower chart uses the full panel width.
- **The version shows in the sidebar**, under the title.
- **Three more LPC checks.** `lpc-heartbeat-timeout` requires the device's own heartbeat to
  announce a timeout of at most 60 s; `lpc-negative-limit` requires a negative limit to be
  rejected; `lpc-failsafe-duration-range` requires a failsafe duration below 2 h to be rejected.
  For the last one `PUT /lpc/{ski}/failsafe?unchecked=true` sends a duration that eebus-go would
  refuse, and `GET /lpc/{ski}/heartbeat` now also returns `heartbeat_timeout_s`.
- **eebus-go, ship-go and spine-go updated** to their current development heads (2026-09-30).
  Most relevant: a write of a complete limit or key-value list is kept in the cache right away,
  so a second write before the device's notify (e.g. OPEV obligations followed by OSCEV
  recommendations, which share one list) no longer reverts the first; SHIP handshake and TLS
  fingerprint checks follow the SHIP test cases; SPINE partial updates merge correctly.

## 1.0.0-rc12

- **The OPEV card shows the right inputs up front.** It learns the phases the device declares
  when the device is selected or the Use cases page opens, instead of on the first write. A
  device with one combined limit for L1-L3 gets a single input and a note that per-phase
  (asymmetric) limits are not possible; other devices go back to L1-L3 without a page reload.
  A write that would drop different per-phase values stops with a message instead of silently
  sending the L1 value.
- **Help page** with a short quick start and what the common errors mean.
- **Test runner: what each test covers and what it is for.** Every scenario has a one-line
  `covers` and `goal`, plus a `hint` where it needs something (a vehicle, a device type); the
  full description is collapsed under Details. Categories are colored, and each row gets a
  green, amber or red stripe after it runs.
- **EEBusTracer capture targets default to 127.0.0.1**, where the testbench serves its live
  feed, so Capture > Start Capture works without typing an address.

## 1.0.0-rc11

- **OPEV and OSCEV work against a device that declares one combined phase.** A device that
  meters all phases together (a wireless pad, a DC charger) declares its current limit on phase
  `abc`. eebus-go's per-phase readers and writers only know `a`, `b` and `c`, so against such a
  device "Apply obligation" failed with `peer_rpc_error` / `missing data` (nothing was sent), a
  read showed no limits or constraints, and `opev-asymmetric`, `opev-limit-roundtrip` and
  `opev-zero-pause` failed.
  - `GET /opev/{ski}` and `GET /oscev/{ski}` add `phases`, the phases the device declares its
    limit on, and fall back to the combined phase for `limits` and `constraints` when the
    per-phase view is empty.
  - A write accepts `{"phase": "each"}` as its only entry: one limit per declared phase, same
    value. The response's `sent` lists what was actually written.
  - A write naming none of the declared phases is refused with `422 phase_not_declared`,
    listing the declared ones, instead of `502 peer_rpc_error` / `missing data`.
  - The dashboard reads the declared phases before every write and shows a single
    "L1-L3 combined" input when the device declares only `abc`.
  - `opev-limit-roundtrip` and `opev-zero-pause` write with `phase: each`. `opev-asymmetric`
    gets the new scenario requirement `opev_phases: [a, b, c]` and is skipped on a
    combined-phase device, which has no per-phase limit to write.
  - The simulated EV takes `combined_phase: true` to publish its measurement and limit on
    `abc`, so this can be reproduced without hardware.

## 1.0.0-rc10

- **EEBusTracer can follow a session live.** Until now the only way to get frames into the
  deep-dive tracer was the frame log plus a manual `import`, which is a snapshot: anything
  captured after it needed another import. Every frame is now also streamed to the tracer's two
  live capture sources, so `eebustracer capture --tcp 127.0.0.1:54546` or
  `eebustracer capture --target 127.0.0.1:4712` shows traffic as it happens. Addresses are
  configurable with `-tracer-feed-tcp` / `-tracer-feed-udp`, and an empty string disables one.

  The two transports differ, and the tracer drives both: the TCP source dials in and only
  reads, so that side is a plain server, while the UDP source announces itself with a single
  datagram and then listens, so that side registers the sender and answers. A tracer that stops
  reading loses lines rather than stalling frame capture.

  This also corrects a wrong comment in `internal/trace`: the frame log's "EEBus Hub" line is
  what the tracer's `import` reads, not what its log tailing accepts -- `--log-file` pointed at
  `frames.log` silently rejects every line.

## 1.0.0-rc9

- **CEVC power limitation curves reach the device.** The curve write is built here now instead
  of going through eebus-go's `WritePowerLimits`, which two things made unusable against a KEO
  device: it reads `constraints[0]` blindly, so on a device whose first constraint belongs to
  the single-demand series -- one slot by definition -- every curve of more than one slot was
  refused locally before anything was sent; and it describes a slot only by its time period,
  while `keo_uc_api` treats the slot duration as mandatory and refused the whole curve
  (`Validation failed for PowerLimitationCurve: A mandatory element was not set`). The write now
  uses the constraints of the writeable constraints series and gives every slot its duration.

## 1.0.0-rc8

- **History is sampled by the server, not by the browser.** `telemetry.Record` used to run only
  inside the snapshot handler, so the chart's history existed only while a tab was polling it:
  a backgrounded tab, whose timers the browser throttles to roughly once a minute, left ragged
  gaps; two open tabs recorded every instant twice; and with nobody watching, nothing was
  recorded at all. A ticker now records one sample per connected peer every five seconds,
  independent of who is looking, which is what the store's twelve-hour depth always assumed.
- **Per-phase chart series keep their position.** `detailValues` compacted the per-phase array
  with `.filter(Number.isFinite)`, so a momentarily absent phase shifted every later phase down
  one slot -- L3's values were drawn on L2's line, in L2's colour. Missing values are now holes
  that break the line, and a position that never carried a value is dropped from the legend
  instead of drawing an empty one.
- **`abc` is documented in the API.** The OPEV and OSCEV limit schemas still advertised
  `enum: [a, b, c]` although rc7 added combined-phase support; a device that reports one value
  for all three phases is written with `phase: "abc"`.

## 1.0.0-rc7

- **A vehicle panel on the dashboard.** The energy-assets card now renders every EV entity the
  device announces as a key/value table -- charge state, SoC, energy charged, charging power,
  per-phase currents, charging power limits (min / max / standby), identification (MAC),
  brand / device name / serial, communication standard, asymmetric charging, sleep mode,
  phases connected and charge strategy -- refreshed with every snapshot. Until now these
  values only surfaced in the raw "Read EV inventory" output.
- **EV series on the detail chart.** Three new units next to current / voltage / charge: the
  vehicle's own per-phase charging current and power (EVCEM) and its charged energy, recorded
  in the history with every snapshot, so the pad's metered input and the EV's draw can be
  compared over time.
- **CEVC power limitation curve.** `PUT /api/v1/cevc/{ski}/power-limits` writes scenario 2 -
  consecutive `{duration_s, power_w}` slots - to the EV entity (`?entity=1,1`), reported as
  the `cevc.write` capability.
- **Combined-phase devices.** A device that measures one combined phase (`acMeasuredPhases`
  `abc` -- a wireless pad, a DC charger) was invisible to eebus-go's per-phase getters and
  writers. Limits can now be written with `phase: "abc"`, and the vehicle record falls back
  to the combined measurement for current and power when no per-phase value exists.

## 1.0.0-rc6

A vehicle in the simulator, so charging behaviour can be watched without hardware.

- **A simulated EV.** Setting `ev: {enabled: true}` on a simulated device plugs a vehicle into
  it: a SPINE sub-entity of the charging station (`[1,1]`) advertising **EVCC, EVCEM, EVSOC
  and OPEV**, with a battery that fills, a per-phase charging current, a charged-energy
  counter, and an identity (name, brand, model, serial) the station reports. `charge_speedup`
  compresses simulated time so a charge is watchable in a couple of minutes rather than hours.
- **It answers to limits, which is the point.** An LPC limit written to the station is shared
  across the vehicle's phases; an OPEV obligation curtails each phase individually. Verified
  end to end: a 6 kW limit takes the vehicle from 16 A to 8.7 A per phase and the battery
  visibly fills more slowly; releasing it returns to 11 kW; a 16/10/6 A asymmetric obligation
  produces exactly 16/10/6 A. A limit that works out below the vehicle's minimum current
  pauses charging instead of undercutting it, as a real vehicle does.
- **The state-of-charge chart populates itself.** SoC flows into the history like any other
  measurement, so the dashboard's *Charge* tab — greyed out until now, because nothing
  reported one — enables itself the moment a device does.
- **The EV side is built from SPINE server features directly**
  (`internal/simulator/ev.go`): eebus-go implements these use cases only for the CEM, the
  other half being firmware in a real vehicle. Two tests cover what a CEM will read and how
  the vehicle answers limits.
- Fixed while building it: measurements published without a complete key set
  (`measurementId` *and* `valueType` *and* `timestamp`) are treated by spine-go as an
  incomplete identifier and broadcast over existing entries per SPINE Table 7 — into an empty
  data set that stores nothing at all, while the update still reports success. A device doing
  this answers every read with an empty list and looks healthy.
- Fixed: a limit's expiry timer could deactivate a *newer* limit written after it was
  started, restoring the older value with it.
- Fixed: `lpc-duration-roundtrip` read the limit back immediately after writing it, with no
  wait for the device to publish it, so it could fail on timing alone and blame the device.
  It now waits for the update event, as its neighbouring scenarios do. **Worth re-running
  against real hardware**: an earlier failure of this scenario there was reported as a device
  fault and may have been this race.

## 1.0.0-rc5

Complete OPEV coverage and full station identity.

- **Station identity (EVSECC).** `GET /api/v1/evsecc/{ski}` returns the full manufacturer
  data — device name/code, serial number, software and hardware revision, vendor name/code,
  brand — plus the operating state; the energy snapshot's `charging_stations` records carry
  the same fields, and the workbench gains a "Station identity" button. Verified against a
  live charging system, which also demonstrated why it matters: the device reports its exact
  software image string, and its placeholder hardware revision became visible immediately.
  The dashboard's intelligence panel shows it as a station-identity info box, refreshed with
  every poll, and the EV entity card now also displays charged energy and per-phase current,
  completing the visible EVCEM scenario 1–3 coverage.
- **All three OPEV spec scenarios are now implemented** (EEBus UC TS OPEV V1.0.1b):
  - *Scenario 1* — per-phase obligations: the current card gains per-phase enable
    checkboxes (single- and two-phase writes), a Pause (0 A) button, and the EV's declared
    min/max/default constraints shown after a read and clamped onto the inputs, as the spec
    requires the Energy Guard to consider them.
  - *Scenario 2* — availability: `POST /api/v1/opev/heartbeat/start|stop` and workbench
    buttons; stopping the heartbeat obliges the EV to fall to a safe current within 4 s
    (OPEV-005).
  - *Scenario 3* — error state: `PUT /api/v1/opev/operating-state` announces or clears the
    Energy Guard failure state (OPEV-007). OSCEV gets the same heartbeat and error-state
    endpoints.
- **A second chart panel for per-phase current, per-phase voltage, and state of charge.**
  One unit at a time, chosen with a segmented control: volts (~230), amps (0–32) and percent
  cannot share an axis without either normalising the values away or stacking axes that
  invite false correlations. Voltage gets a tight, zero-suppressed scale, so a sag under load
  is visible rather than a flat line; current draws one line per phase in the phase colours,
  and charge is a fixed 0–100 %. Hovering either panel inspects the same instant on both — a
  crosshair on each and a single tooltip carrying the values of both, click to lock it. Units
  with no data in the window are disabled, and when a device reports none of them (an idle
  charging station, typically) the whole panel stays hidden instead of showing empty axes.
- **Message tracer rebuilt around a stream you can actually read.** New frames are prepended
  incrementally; rows already on screen are never re-rendered by a poll, so an opened frame
  can no longer be closed (or lose your text selection) when the next message arrives. The
  peer filter became three multiselect dropdowns — peers, classifiers, functions — populated
  from the captured traffic. They filter by exclusion: everything (heartbeats included) is
  visible by default, unchecking hides it, new values always start visible, and the choices
  persist per browser — so "hide the heartbeat" is one click, once.
- **Station identity in Devices & network too**: the device detail pane shows the same
  identity box as the dashboard (serial, software revision, vendor, brand, operating state).
- The SSH-tunnel recipe for reaching a device SHIP port over VPN/NAT is now in QUICKSTART,
  verified end to end against a live charging system (`ssh -N -L` + a static 127.0.0.1 peer).
- **Four new scenarios**: `opev-asymmetric` (a different obligation per phase must survive
  readback unaveraged, OPEV-002), `opev-zero-pause` (the 0 A pause signal),
  `opev-heartbeat-loss` and `opev-error-state` (both verified passing against a live
  charging system; the write scenarios require a vehicle, as documented).

## 1.0.0-rc4

The control half of a HEMS: per-phase charging-current management.

- **OPEV — Overload Protection by EV Charging Current Curtailment.** Write per-phase current
  *obligations* the EV must not exceed (site-fuse protection), read them back, and read the
  EV's declared min/max/default constraints. `GET /api/v1/opev/{ski}`,
  `PUT /api/v1/opev/{ski}/limits`.
- **OSCEV — Optimization of Self-Consumption During EV Charging.** The same mechanism with
  advisory semantics: per-phase current *recommendations* the EV may follow (solar excess).
  `GET /api/v1/oscev/{ski}`, `PUT /api/v1/oscev/{ski}/limits`.
- **OHPCF — Heat Pump Compressor Flexibility.** Read a compressor's flexibility offer:
  optional power consumption, requested power, pausability, minimal run/pause windows.
  `GET /api/v1/ohpcf/{ski}`.
- The Use-case workbench gains a per-phase current card (L1/L2/L3 amps, apply as obligation
  or recommendation, release, read back) and a heat-pump flexibility card; the capability
  catalog and device browser show the new typed operations.
- New scenarios: `opev-limit-roundtrip`, `opev-constraints`, `oscev-read`, `ohpcf-read`.
  Verified against a live charging system: the two OPEV scenarios correctly expose a real
  device behaviour — the use case is announced permanently while the EV entity it lives on
  only exists during a session, so they fail (not skip) on an idle device, by design.
- **Scenario peer resolution now handles the truststore workflow**: with no `peers:` entries
  in the config and exactly one connected peer, that peer is used automatically. Ambiguity
  (two or more connected) still fails loudly, preserving the original guarantee.
- Underneath: the vendored eebus-go moved forward eleven days (2026-07-20 → 2026-07-31),
  bringing the three new use-case clients plus an upstream conformance fix (#253: an Energy
  Guard client now ignores `useCaseAvailable` during discovery, per SPINE UCD-01 /
  TC_SPINE_RTC_003). ship-go and spine-go pins are unchanged; the single vendor patch
  reapplied cleanly and the frame-tap pin test still holds.

## 1.0.0-rc3

Field-report fixes, mostly around one theme: the launch directory could silently change
everything.

- **Device explorer and use-case browser rendered nothing in rc2.** Two functions shared the
  name `renderProfile` (device detail vs. charge-profile builder), and in JavaScript the later
  declaration silently wins — selecting a peer rendered the wrong one. Renamed, and CI now
  fails on duplicate top-level function declarations, which `node --check` cannot see.
- **The launch directory no longer matters.** `eebus.yaml`, the data directory (and with it
  the identity/SKI!), and `scenarios/` were all resolved against the *current working
  directory* — starting the release binary from anywhere else silently ignored the edited
  config (so `simulator.enabled: false` "didn't work"), minted a **new identity**, and broke
  every existing pairing. Defaults now fall back to the executable's own directory, and
  startup prints the resolved config path and data directory unmissably.
- **Pairings initiated from the device's side now survive a testbench restart.** A device
  that paired *itself* to the testbench (auto-accepted) never passed through the trust API,
  so nothing was persisted and reconnection after a restart depended entirely on the device's
  own retry policy — which gives up. Every completed connection is now persisted to
  `trusted-skis.json` and re-dialled at the next start. Verified with a two-instance restart
  cycle: reconnect within seconds, no re-pairing.
- **The device browser and use-case workbench now show real data.** The profile endpoint
  carried only flat use-case name strings — a Go-rewrite gap — while the dashboard rendered
  fields (availability, actor, version, scenarios, catalog labels) that only the old Python
  facade ever served, so every capability chip claimed NOT ADVERTISED and the browser cards
  were empty. The profile now includes `use_case_details`, enriched per entity from live
  NodeManagement discovery plus the documented catalog; entity addresses also render again
  (the JS still expected the facade's `{entity: [...]}` wrapper). Verified against a live
  charging system: six use cases with actors, versions, and scenario lists.
- **Expanded trace and event rows stay expanded.** Both tables rebuild on every live
  update, which collapsed an opened frame within seconds unless the stream was paused.
  Expansion is now tracked per frame (by its sequence number) and re-applied on each render.
- Clean shutdowns send mDNS goodbyes (verified); a hard kill cannot, so a stale scan entry on
  a device is possible but — with the identity now stable — harmless. Documented in
  QUICKSTART's troubleshooting table.

## 1.0.0-rc2

The debugging release: the testbench can now show what is actually on the wire, judge it
against the standard, and drive shaped load profiles — and it speaks three languages while
doing it.

### Message trace and conformance checking

- **New "Message trace" dashboard page and `/api/v1/trace` endpoints.** Every SHIP frame is
  captured at the websocket layer, *before* the stack's own JSON repairs — the vendored stack
  silently rewrites malformed payloads (including `[]` → `{}`), which used to destroy exactly
  the evidence needed when a device sends structurally broken messages.
- **Built-in conformance checker** (see `internal/conformance`): every frame is checked
  against the EEBUS JSON encoding rules (SHIP TS 1.0.1 §11.4/§11.5) and the SPINE datagram
  rules (SPINE TS ProtocolSpecification 1.3.0 §5). Detected fault classes include objects
  carrying several elements, empty objects, empty array instances such as
  `"permittedValueSet":[[]]` ("arrays where objects are expected"), missing mandatory header
  elements, invalid `cmdClassifier`, replies without `msgCounterReference`, trailing NUL
  bytes, and msgCounter reuse. A per-peer session correlates the device's own declared
  measurement units with later values, catching thousand-fold scale faults (16 A sent as
  16000 A). Every finding carries its reference into the standard.
- **Conformance summary with jump-to-evidence**, and non-conformant frames surfacing as
  `spine`-level events.

### New test scenarios

`conformance-window`, `mpc-phase-plausibility`, `mpc-phase-consistency`,
`lpc-failsafe-window`, `lpc-duration-roundtrip`, `ev-charged-energy` — each aimed at a fault
class seen from real devices, with the standard reference in its description. The runner
gained `post`/`delete` verbs, `expect_status`, `each_less_than`, `sum_matches`,
`duration_at_least/at_most`, and array indexing in assertion paths.

### Dashboard

- **Complete localization** in English, German, and simplified Chinese — every string, not
  just the headings — with CI guarding the dictionaries against drift.
- **Phase balance panel**: per-phase power, current, and voltage per source with asymmetric
  loading flagged (a two-phase charger on a three-phase connection is now visible at a
  glance). The simulated device publishes a deliberately asymmetric profile to demonstrate.
- **Charge profile builder**: timed sequences of LPC limits with presets and a preview, run
  live (each step carries its own duration as a dead-man's switch) or exported as scenario
  YAML.
- The API reference (`/docs`, `/redoc`) is now fully embedded and works offline; the spec is
  also served under the documented `/api/v1/openapi.yaml` path.

### EEBusTracer bundled and auto-started

The release archive now includes [EEBusTracer](https://github.com/uhl/EEBusTracer) (MIT,
pinned v0.7.0) for offline deep dives. `serve` spawns it automatically on
`http://127.0.0.1:8090` when the binary sits next to the executable, links it from the
dashboard sidebar (new tab — it is a separate product), and appends every raw frame to
`<data-dir>/frames.log` for importing in its UI. `-tracer=false` / `-tracer-port` /
`-frame-log` control it; an explicit `tracer_url` in `eebus.yaml` links a self-managed
instance instead.

### Validated against real hardware

Verified end to end against a live charging system over Wi-Fi: mutual SHIP pairing, LPC
reads and writes, and the complete scenario suite. The new scenarios caught real device
behaviour from the outside on the first run — a limit write silently not applied on
readback, failsafe reads answering "data not available" because the device announces keys
whose out-of-range values its stack drops, and missing limit-update notifications after
state-only writes — each reported with its reference into the standard.

### Housekeeping

- Release targets are now linux/amd64, windows/amd64, and **darwin/arm64** (Apple Silicon);
  linux/arm64 was dropped. `scripts/build-dist.sh` builds the same archives locally.
- Removed two dead UI areas whose endpoints did not exist in the Go rewrite (RAW JSON-RPC
  card, Network namespace panel), and the last stale Python-facade prose.

## 1.0.0

First released version. The tool is a single static executable that acts as an EEBUS energy
manager against a device under test, with a web dashboard, a REST API, a YAML scenario runner
and built-in simulated devices.

Validated against real hardware over Wi-Fi: discovery, mutual SHIP pairing, LPC limit writes
honoured down to the device's own commanded charging current, MPC telemetry during a live
charging session, and a sustained run with **zero SHIP disconnects**.

### Fixed in this release

- **Runtime trust is now persisted.** Trusting a device through the API or dashboard was
  in-memory only, so a restart left the tool idle next to a device it had just paired with. The
  only durable route was a `peers:` entry with a literal SKI, which does not survive the device
  being re-imaged. Decisions are now stored in `trusted-skis.json` in the data directory and
  restored at startup.
- **Recovery from a rotated device certificate.** If a device presented a new certificate under
  an unchanged SKI — what happens when it is re-imaged or re-commissioned, since the SKI derives
  from the key pair — the cached certificate no longer matched and *every* subsequent connection
  was rejected with `identifier conflict`, permanently, until the process was restarted. The
  cached entry is now cleared and re-registered automatically, rate-limited per device.
- **Scenarios could run against the wrong device.** A scenario's `peer:` name was compared
  against the mDNS instance name reported by `/api/v1/peers`, which never equals the configured
  name, so the lookup always missed and silently fell back to the first peer in the list. With a
  simulator enabled that is a different device: `lpc-failsafe` asserted against the simulator
  while reporting results for the real one. The name is now resolved through the configured
  `peers:` list, and a scenario that cannot identify its target fails loudly.
- **`GET /peers/{ski}/profile` was missing `use_cases`.** Only the nested `raw_use_cases` form
  was returned, so `device-profile-discovery` asserted on a field that did not exist. Both
  shapes are now present.
- **A dial address can now be pinned, so discovery cannot redirect it to another device.**
  Discovered records are keyed by mDNS instance name and iterated in randomised order, so two
  devices announcing the *same* SHIP id break address resolution: their names collide, mDNS
  renames them repeatedly, and records end up cross-linked — one device's SKI carried by an entry
  holding another device's hostname and addresses. The dial target then changed between attempts,
  and every wrong guess burned a full TCP timeout, which was enough to exhaust the trust window.
  An IPv4 literal in a peer's `host` now fixes the address for that SKI in `mdns` mode as well as
  `static`. Found against real hardware where several units shipped the same placeholder serial.
- **A newly generated identity is now announced loudly.** The SKI comes from the key pair in the
  data directory, so starting with an empty one — which unpacking a release beside the old copy
  does — silently minted a new identity. Devices paired with the previous one then refused every
  connection with `close 4452` while their pairing UI still reported success, because the stale
  entry was still listed and still trusted. Startup now logs whether the identity was loaded or
  generated, with the SKI, and warns explicitly when it is new.
- **The shipped `eebus.yaml` was never read.** The binary defaulted to `config/eebus.yaml` while
  the release archive unpacks `eebus.yaml` beside the executable, so a bare
  `./eebus-testbench serve` matched neither and started on zero-config defaults — silently
  discarding everything in the file the archive tells you to edit, configured peers included.
  Both layouts are now resolved, `config/eebus.yaml` first.
- **A discovery blackout is now reported instead of looking like an empty network.** When no peer
  has ever been seen over mDNS, `GET /api/v1/diagnostics/network` says so in `discovery` and in
  `warnings`, the dashboard shows it, and it is logged once after 30 s. Receiving nothing and
  there being nothing to receive were previously indistinguishable — the common cause is
  multicast not being forwarded between wireless access points, which leaves unicast (and so
  SHIP itself) working perfectly while neither side ever discovers the other.
- **The announced serial now carries a SKI fragment** (`testbench-01-a1b2c3d4`). Two identities
  built from one config file were previously indistinguishable in a device's paired-device list —
  same brand, model, serial and SHIP id, differing only in the SKI, which such lists rarely show.
  Pairing the wrong row looked like success and connected nothing. Trust is keyed on the SKI, so
  this only relabels an identity and does not invalidate an existing pairing.

### Changed

- **This testbench now advertises itself as available for pairing by default,** and advertising is
  no longer tied to accepting silently. `auto_accept` defaults to **true**, which sets `register=true`
  in our mDNS record; devices commonly list only peers advertising that, so the previous default
  left the testbench absent from the device's pairing list — showing the built-in simulated device
  while hiding the energy manager, which reads as a broken tool. The new `require_approval: true`
  (or `-require-approval`) keeps the advertisement and still stops each incoming request for an
  approve/deny decision. Upstream drives both from one flag, so these were previously
  mutually exclusive.
- **EV data adds sleep mode and the full manufacturer nameplate.** `in_sleep_mode` distinguishes a
  sleeping vehicle — which reports connected while every measurement reads null — from a fault,
  and `manufacturer` now returns device name, code, serial, brand, vendor and revisions as
  separate fields instead of one string.
- **The dashboard shows its own SKI permanently,** in the sidebar, with click-to-copy. It is the
  one value a device needs in order to pair, and it previously appeared only in the startup log
  and via `GET /api/v1/identity`.
- **Light, dark, or follow the system.** The dashboard was dark only. Appearance is now a sidebar
  setting with three states; "Match system" is the default and keeps tracking the OS if it
  changes while the page is open. The choice persists per browser.
- Distribution is a per-platform zip containing the executable, a ready-to-edit `eebus.yaml`,
  the scenario library and sample scripts. Linux (amd64, arm64) and Windows (amd64).
- Docker packaging and the previous Python service have been removed; the tool is one binary.
  Python examples are retained in `examples/` as REST reference code.
- `GET /api/v1/version` now reports the version stamped at release build time instead of a
  hardcoded string. A locally built binary reports `dev`.

## Known issues

### In this tool

- **Only one device of a model family can be driven at a time** when several report the same
  SPINE device address. SPINE keys remote devices by that address, so the second device's
  entities are shadowed and all of its LPC/MPC reads fail with *"no entity supporting this use
  case"* even though its use cases are listed. Workaround: keep one such device connected and
  set the others to `trust: manual`.
- **Measurement scenarios fail rather than skip when there is nothing to measure.**
  `mpc-live-power`, `mpc-electrical-quality` and `ev-charging-measurements` assert non-null
  readings, so with no vehicle connected — or against a device that reports only total power and
  no per-phase detail — they report `failed` when `skipped` is the honest result
  (`expected a non-null value`, `expected length > 0`). The requirement should be capability- and
  session-gated the way the other scenarios are. Run them during an active charging session.
- **Test coverage is uneven.** `eebusgo`, `identity`, `netfilter`, `scenario`, `staticmdns` and
  `truststore` have unit tests; `config`, `httpapi`, `simulator` and `announce` do not.
- **Release binaries are unsigned.** Windows SmartScreen will warn on first run and some
  endpoint-protection agents will hold the download for scanning.
- **No OPEV, OSCEV or OHPCF**, not even through raw RPC — `eebus-go` does not implement them at
  the pinned revision, so there is no local feature to send from. This matters mainly for OPEV's
  EV current-limit write, which some other tools offer; it would have to be built directly on
  SPINE `LoadControl`. See `docs/20-use-case-matrix.md`.
- **Discovery needs multicast to reach this host.** The tool reports a blackout but cannot repair
  one. On a multi-AP wireless network, put the host and the device on the same access point, or
  pin the device with a `peers:` entry, which does not use discovery at all.
- **`.local` hostnames never resolve, on any host.** The release binaries are built with
  `CGO_ENABLED=0` so that they run anywhere without runtime dependencies, and that selects Go's
  own resolver, which does not consult NSS — so `nss-mdns`/`libnss-mdns` is bypassed however it is
  configured, and installing it changes nothing. (An earlier version of these notes claimed it
  helped; it does not.) A hostname is dialled before the addresses, so each attempt spends one
  failed lookup before falling back to the IP addresses from the mDNS record, which do work.
  Networks whose DNS answers the search-domain form (`<host>.local.<domain>`) with an unrelated
  record hit the same path. Cost is a fast failure per attempt, not a hang.

### Device behaviour worth knowing (not tool defects)

These were observed during validation. The tool reports what the device sends; each of these
is the device's own behaviour.

- **A limit may be reported back late.** A device can accept and apply a limit while still
  reporting the previous value for several seconds, so a read immediately after a write can look
  like a failed write. Confirm against the device's own view where possible.
- **All-null MPC values mean the device is not reporting measurements**, normally because no
  charging session is active — not a parsing failure.
- **A large limit step-down may abort power transfer instead of throttling.** One device dropped
  from 11 kW to standby when the limit was cut by roughly 60 % in a single step, and did not
  resume when the limit was raised again; the session had to be restarted. Step limits down
  gradually if the device is sensitive to this.
- **A device may enforce a limit correctly while reporting `is_active: false`,** or continue
  enforcing a limit whose duration has expired. Treat the device's own enforced value as
  authoritative over its EEBUS report when the two disagree.
