"""A tiny, restricted boolean/arithmetic expression language for report specs
(judge/report_spec.py) -- never Python's own eval() over attacker-reachable
text. A report spec's `where`/`assert`/`value` strings are evaluated against one
row (a flat dict of already-extracted field values, never a nested object or a
record straight from the book), so the grammar never needs attribute access,
subscripting, or calls at all -- and this module refuses every node outside a
fixed whitelist rather than trying to sandbox a fuller language.

Grammar: comparisons (==, !=, <, <=, >, >=, in, not in), boolean combinators
(and, or, not -- `and`/`or` short-circuit left to right, so a guard such as
`amount != None and amount > 0` stops at its first false operand), arithmetic
(+, -, *, /, %, unary -), names (looked up in the row dict), literals
(str/int/float/bool/None), and list/tuple display (for `in`/`not in` against a
literal set).

A name the row does not carry at all raises MissingField (an ExprError), the
moment the expression reads it. It is never None: a field that is present
and null is a value, a field that is absent is missing evidence, and missing
evidence never passes -- `status != 'failed'`, `status not in [...]` and
`not status` over a row with no `status` would all be silently true if absent
read as None. Callers (judge/report_spec.py) turn MissingField into
not_evaluable, never met."""
import ast

_ALLOWED_BINOPS = (ast.Add, ast.Sub, ast.Mult, ast.Div, ast.Mod)
_ALLOWED_CMPOPS = (ast.Eq, ast.NotEq, ast.Lt, ast.LtE, ast.Gt, ast.GtE, ast.In, ast.NotIn)


class ExprError(ValueError):
    """An expression used a construct this language refuses, or a row carried
    a value a comparison/arithmetic op can't act on -- raised, never silently
    coerced, so a spec bug fails the run closed instead of mis-scoring a claim."""


class RecordValueError(ExprError):
    """A value a row carries (null, the wrong type, a zero divisor) made the
    expression undecidable. The record is the problem, not the spec: a caller
    scores the claim not_evaluable. `field` is the row field the offending
    operand reads and `value` that operand's value (`derived` when the operand is a computation over the
    field, not the field itself), so a reason can name both.
    An expression that fails on its own literals (`1 / 0`) is a plain ExprError:
    that is a spec mistake and stops the report."""

    def __init__(self, message, field, value, derived=False, divisor=False):
        super().__init__(message)
        self.field = field
        self.value = value
        self.derived = derived  # the value is an operand's computed result, not the field's own value
        self.divisor = divisor  # the operand is a divisor that came out 0


class MissingField(ExprError):
    """The expression read a name the row does not carry. Missing evidence,
    not a spec bug: a caller scores it not_evaluable."""

    def __init__(self, name):
        super().__init__(f"field {name!r} is missing from this row")
        self.name = name


def _names(node):
    return [n.id for n in ast.walk(node) if isinstance(n, ast.Name)]


def _fail(message, *operands, divisor=False):
    """RecordValueError when one of the (node, value) operands reads a row
    field, else a plain ExprError: an expression over only its own literals
    is a spec mistake. An operand that is not a number is blamed before one
    that is, so `n * 2 + m` over m = [1] names m."""
    reading = [(node, value) for node, value in operands if _names(node)]
    reading.sort(key=lambda nv: isinstance(nv[1], (int, float)) and not isinstance(nv[1], bool))
    if reading:
        node, value = reading[0]
        return RecordValueError(message, _names(node)[0], value, derived=not isinstance(node, ast.Name),
                                divisor=divisor)
    return ExprError(message)


def _node_eval(node, row):
    if isinstance(node, ast.Expression):
        return _node_eval(node.body, row)
    if isinstance(node, ast.Constant):
        if isinstance(node.value, (str, int, float, bool)) or node.value is None:
            return node.value
        raise ExprError(f"unsupported literal: {node.value!r}")
    if isinstance(node, ast.Name):
        if node.id not in row:
            raise MissingField(node.id)
        return row[node.id]
    if isinstance(node, (ast.List, ast.Tuple)):
        return [_node_eval(e, row) for e in node.elts]
    if isinstance(node, ast.UnaryOp):
        operand = _node_eval(node.operand, row)
        if isinstance(node.op, ast.Not):
            return not operand
        if isinstance(node.op, ast.USub):
            try:
                return -operand
            except TypeError as e:
                raise _fail(f"unary '-' over a non-numeric value ({operand!r}): {e}", (node.operand, operand)) from e
        raise ExprError(f"unsupported unary operator: {type(node.op).__name__}")
    if isinstance(node, ast.BoolOp):
        # Short-circuit, in order: an operand after the deciding one is never
        # evaluated, so it can't raise.
        is_and = isinstance(node.op, ast.And)
        for v in node.values:
            value = bool(_node_eval(v, row))
            if is_and and not value:
                return False
            if not is_and and value:
                return True
        return is_and
    if isinstance(node, ast.BinOp):
        if not isinstance(node.op, _ALLOWED_BINOPS):
            raise ExprError(f"unsupported operator: {type(node.op).__name__}")
        left, right = _node_eval(node.left, row), _node_eval(node.right, row)
        operands = ((node.left, left), (node.right, right))
        if left is None or right is None:
            raise _fail("arithmetic over a field this row does not carry (None)",
                        *[(n, v) for n, v in operands if v is None])
        if isinstance(node.op, (ast.Div, ast.Mod)) and right == 0:
            raise _fail(f"division by zero ({left!r} {'%' if isinstance(node.op, ast.Mod) else '/'} 0)",
                        (node.right, right), divisor=True)
        if isinstance(node.op, ast.Mod) and isinstance(left, str):
            # str % x is string formatting, never arithmetic: it can raise ValueError or quietly succeed
            raise _fail(f"arithmetic over incompatible types ({left!r}, {right!r})", (node.left, left))
        ops = {ast.Add: lambda a, b: a + b, ast.Sub: lambda a, b: a - b,
               ast.Mult: lambda a, b: a * b, ast.Div: lambda a, b: a / b, ast.Mod: lambda a, b: a % b}
        try:
            return ops[type(node.op)](left, right)
        except (TypeError, ValueError, OverflowError) as e:
            # A sealed record's field can be any JSON scalar type -- a row
            # value this arithmetic expects numeric but finds a str/list/dict
            # (claude-security finding, this job, CWE-754) must fail closed
            # as ExprError, not an uncaught TypeError.
            raise _fail(f"arithmetic over incompatible types ({left!r}, {right!r}): {e}", *operands) from e
    if isinstance(node, ast.Compare):
        if len(node.ops) != 1 or len(node.comparators) != 1:
            raise ExprError("chained comparisons are not supported")
        op = node.ops[0]
        if not isinstance(op, _ALLOWED_CMPOPS):
            raise ExprError(f"unsupported comparison: {type(op).__name__}")
        left, right = _node_eval(node.left, row), _node_eval(node.comparators[0], row)
        if isinstance(op, ast.Eq):
            return left == right
        if isinstance(op, ast.NotEq):
            return left != right
        if isinstance(op, (ast.In, ast.NotIn)):
            # right is the container (a List/Tuple literal in practice, so
            # usually safe) -- but a row-derived `right` (e.g. a missing field
            # evaluating to None, or a non-container value) makes `in` raise a
            # bare, uncaught TypeError instead of this module's own ExprError,
            # breaking the "a spec bug fails the run closed" promise every
            # caller relies on (desk-review finding, this job).
            try:
                found = left in right
            except TypeError as e:
                raise _fail(f"'in'/'not in' against a non-container value ({right!r}): {e}",
                            (node.comparators[0], right), (node.left, left)) from e
            return found if isinstance(op, ast.In) else not found
        operands = ((node.left, left), (node.comparators[0], right))
        if left is None or right is None:
            raise _fail("ordering comparison over a field this row does not carry (None)",
                        *[(n, v) for n, v in operands if v is None])
        ordering = {ast.Lt: lambda a, b: a < b, ast.LtE: lambda a, b: a <= b,
                    ast.Gt: lambda a, b: a > b, ast.GtE: lambda a, b: a >= b}
        try:
            return ordering[type(op)](left, right)
        except TypeError as e:
            # Same incompatible-types gap as the BinOp branch above, for
            # <, <=, >, >= (claude-security finding, this job, CWE-754).
            raise _fail(f"ordering comparison over incompatible types ({left!r}, {right!r}): {e}", *operands) from e
    raise ExprError(f"unsupported expression node: {type(node).__name__}")


def eval_expr(expr, row):
    """Evaluate `expr` (a string) against `row` (a flat dict). Raises ExprError
    for anything outside the grammar this module documents -- never falls back
    to Python's own eval()/exec(): `expr` is parsed with ast.parse(mode="eval")
    into a syntax tree and walked by _node_eval's own whitelist (Compare/BoolOp/
    UnaryOp/BinOp/Name/Constant/List/Tuple only -- no Call, Attribute, Subscript
    or Lambda node is ever accepted), so no arbitrary code can run even though
    `expr` ultimately comes from a report spec file a caller supplies."""
    try:
        tree = ast.parse(expr, mode="eval")
    except SyntaxError as e:
        raise ExprError(f"not a valid expression: {expr!r}: {e}") from e
    return _node_eval(tree, row)


def check_expr(expr):
    """Validate `expr`'s grammar without evaluating it, so a spec mistake (bad
    syntax, an unsupported operator or node, a chained comparison) is found
    whether or not any row would reach it. Returns the sorted names it reads;
    raises ExprError for what eval_expr would refuse on grammar alone."""
    try:
        tree = ast.parse(expr, mode="eval")
    except SyntaxError as e:
        raise ExprError(f"not a valid expression: {expr!r}: {e}") from e
    for node in ast.walk(tree):
        if isinstance(node, ast.BinOp) and not isinstance(node.op, _ALLOWED_BINOPS):
            raise ExprError(f"unsupported operator: {type(node.op).__name__}")
        if isinstance(node, ast.UnaryOp) and not isinstance(node.op, (ast.Not, ast.USub)):
            raise ExprError(f"unsupported unary operator: {type(node.op).__name__}")
        if isinstance(node, ast.Compare):
            if len(node.ops) != 1 or len(node.comparators) != 1:
                raise ExprError("chained comparisons are not supported")
            if not isinstance(node.ops[0], _ALLOWED_CMPOPS):
                raise ExprError(f"unsupported comparison: {type(node.ops[0]).__name__}")
        if isinstance(node, ast.Constant) and not (isinstance(node.value, (str, int, float, bool))
                                                    or node.value is None):
            raise ExprError(f"unsupported literal: {node.value!r}")
        if not isinstance(node, (ast.Expression, ast.Constant, ast.Name, ast.List, ast.Tuple, ast.UnaryOp,
                                 ast.BoolOp, ast.BinOp, ast.Compare, ast.Load, ast.And, ast.Or, ast.Not,
                                 ast.USub, ast.UAdd, *_ALLOWED_BINOPS, *_ALLOWED_CMPOPS)):
            raise ExprError(f"unsupported expression node: {type(node).__name__}")
    return sorted({n.id for n in ast.walk(tree) if isinstance(n, ast.Name)})
