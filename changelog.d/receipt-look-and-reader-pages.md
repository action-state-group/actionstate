<!-- changelog: report/viewer/CHANGELOG.md -->
### Changed: the deal receipt's new look, and pages that speak to their reader (#4572)

- The deal receipt is drawn as a paper slip: the stamp sits at the top beside the headline, the steps run in two lanes
  (yours and the other side's), and one bar at the foot of the screen jumps to "What happened", "Left out" (on a copy
  made for someone else) and "Check it yourself". The jumps are plain links: they glide for about a quarter second, and
  jump at once when the reader's system asks for reduced motion. The bar is left out of print.
- Steps and the stamp rows open on arrival, so nothing that holds a signature starts folded. A step a copy carries
  without its contents is drawn as a closed mark.
- Each page opens with one line that says who made it and for whom ("Made by your agent's tool from your own records,
  for you." on your own page). On a copy made for someone else, the headline and the lines under it are said from that
  reader's side: the other side's half is theirs, and each side is named by its role.
- The deal line at the top of the page reads "Checked when you opened it" and says the command that runs the deal rules
  is under "Check it yourself" in the technical details. It no longer ends in the command.
