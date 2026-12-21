# deal

Use this for any errand of the user's that ends in a checkout, payment, order, booking, signature,
cancellation, or sharing of their contact details or credentials, and to ask for and answer evidence in an
evidence book (`capsulectl deal`, `capsulectl book`).

The skill is one file: [SKILL.md](SKILL.md). Read it in full and follow it; it is the only copy of the
procedure, the five-verbs table and the command reference, and this file repeats none of it. Its
[references](references/) are read where SKILL.md names them, and the `book` commands run only after
[references/book.md](references/book.md).

Before you run a command, check it with its own help (`capsulectl deal <command> --help`,
`capsulectl book <command> --help`): CI checks that every command and flag SKILL.md names exists there.
