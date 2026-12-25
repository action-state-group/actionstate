- The viewer draws the Checkup as a mode of the shared contract report (actionstate#3187): the module
  `capsuleviewer.report.checkup/v0` over an `actionstate.checkup/v0` record, registered by the host
  (`EvidenceGraph.checkupModule`), and the Go package `report/viewer/go/checkup` that carries it for
  Go page builders. It is drawn for the owner's copy only, names the zone of every time, and draws no
  count from a bundle whose signatures did not check.
