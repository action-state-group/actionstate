### Changed

- The closed row of a deal's receipt reads "Dispute a term", and its command line is introduced by "To dispute it:", matching the window tile's "dispute" (#780).
- "Going as agreed so far" draws no "Waiting" label under it: both sides have spoken, and the sentence below gives the dispute window's date when there is one. The waiting seal stays (#829, #869).
- A deal with a ruling draws no window tile, because the only window a copy carries is the dispute window and the challenge window is the adjudicator's own. Its "Challenge the ruling" row is drawn on the holder's own copy even after the dispute window ends, and says "The adjudicator sets the deadline; this copy doesn't show it." The Technical details column reads "Dispute window ends" (#869).

### Fixed

- A shared copy whose report lists nothing as left out says "The file lists nothing as left out." instead of ending "Left out of this copy: ." on an empty list (#443).
- An opened sample deal on the owner's History page says "Met" once, not on two lines (#877).
- The ruling step's tint on the deal receipt reaches left of its round icon, so the icon sits inside the tint and not on its edge (#989).
