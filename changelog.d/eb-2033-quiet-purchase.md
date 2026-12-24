### Changed

- While the witness schedule is running (it sent within its last two intervals), a purchase from a shop that keeps no
  signed records of its own is agreed without a stamp of its own, and `capsulectl deal tick --unless-scheduled` makes the
  receipt ready without contacting anyone: it reads not witnessed until the next scheduled send. Two-sided agreements,
  rulings and profiles with no running schedule stamp at once, as before (#2033).
