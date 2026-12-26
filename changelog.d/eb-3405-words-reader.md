- **The receipt page reads an own copy that carries the holder's words** ([#3405](https://github.com/action-state-group/actionstate/issues/3405)).
  The holder's own copy may carry `book.words`; the page refused such a copy as an unknown member and drew no
  receipt. It now accepts the member on an own copy only and draws nothing from it. `capsulectl`'s check is what
  checks the words; the page does not. A counterparty or adjudicator copy that carries them is still refused.
