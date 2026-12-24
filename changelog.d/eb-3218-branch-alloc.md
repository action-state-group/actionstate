### Fixed

- A received record with a `seq` past the records held no longer makes a reader allocate for it: it chains to nothing and is left unread (#3218).
