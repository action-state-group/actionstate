- Recovery eval (#2428): a release rests on the newest full run being at most 14 days old and passing, not on a run of its
  own commit; a change to the eval's own code since that run needs a new one. The check prints the run's date, commit and result.
