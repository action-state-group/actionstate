- ARD demo: with `ARD_DEMO_DIR` set, the demo home, Goose root, adapter, testbed, capsule-anchor checkout, release-set cache
  and the printed reset and seed commands are inside that folder, so a run leaves nothing of its own in the home folder
  (a folder's own variable still wins). capsulectl and its plugins stay under `~/.local`; `demo.py reset --end-of-run` names
  them and the command that removes them (#3804).
