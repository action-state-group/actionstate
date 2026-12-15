"""Unit tests for compiler/safe_expr.py's restricted expression grammar."""
import pathlib
import sys
import unittest

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

from safe_expr import ExprError, MissingField, RecordValueError, check_expr, eval_expr  # noqa: E402


class Literals(unittest.TestCase):
    def test_numbers_strings_bools_none(self):
        self.assertEqual(eval_expr("1", {}), 1)
        self.assertEqual(eval_expr("1.5", {}), 1.5)
        self.assertEqual(eval_expr("'x'", {}), "x")
        self.assertIs(eval_expr("True", {}), True)
        self.assertIs(eval_expr("None", {}), None)


class Names(unittest.TestCase):
    def test_name_looked_up_in_row(self):
        self.assertEqual(eval_expr("amount", {"amount": 42}), 42)

    def test_missing_name_raises_missing_field_never_none(self):
        with self.assertRaises(MissingField):
            eval_expr("amount", {})

    def test_present_null_is_none(self):
        self.assertIsNone(eval_expr("amount", {"amount": None}))


class Comparisons(unittest.TestCase):
    def test_equality(self):
        self.assertTrue(eval_expr("amount == 42", {"amount": 42}))
        self.assertFalse(eval_expr("amount == 42", {"amount": 1}))

    def test_ordering(self):
        self.assertTrue(eval_expr("amount < 0", {"amount": -5}))
        self.assertFalse(eval_expr("amount < 0", {"amount": 5}))

    def test_ordering_against_a_missing_field_is_an_error_not_a_guess(self):
        with self.assertRaises(ExprError):
            eval_expr("amount < 0", {})

    def test_equality_against_a_missing_field_is_missing_not_false(self):
        with self.assertRaises(MissingField):
            eval_expr("amount == 42", {})


class MissingNeverPassesANegation(unittest.TestCase):
    """A record without `status` must never read as `status != 'failed'`."""

    def test_not_equal(self):
        with self.assertRaises(MissingField):
            eval_expr("status != 'failed'", {})

    def test_not_in(self):
        with self.assertRaises(MissingField):
            eval_expr("status not in ['failed', 'void']", {})

    def test_not(self):
        with self.assertRaises(MissingField):
            eval_expr("not status", {})

    def test_missing_field_is_an_expr_error(self):
        self.assertTrue(issubclass(MissingField, ExprError))

    def test_present_values_still_negate(self):
        self.assertTrue(eval_expr("status != 'failed'", {"status": "ok"}))
        self.assertTrue(eval_expr("not status", {"status": None}))


class ShortCircuit(unittest.TestCase):
    def test_and_stops_at_the_first_false_operand(self):
        self.assertFalse(eval_expr("amount != None and amount > 0", {"amount": None}))

    def test_or_stops_at_the_first_true_operand(self):
        self.assertTrue(eval_expr("amount == None or amount > 0", {"amount": None}))
        self.assertTrue(eval_expr("ok or missing_field > 0", {"ok": True}))

    def test_a_later_operand_is_still_read_when_it_decides(self):
        with self.assertRaises(MissingField):
            eval_expr("ok and missing_field > 0", {"ok": True})

    def test_results_are_bools(self):
        self.assertIs(eval_expr("a and b", {"a": 1, "b": 2}), True)
        self.assertIs(eval_expr("a or b", {"a": 0, "b": ""}), False)

    def test_in_and_not_in(self):
        self.assertTrue(eval_expr("amount in [1, 2, 3]", {"amount": 2}))
        self.assertFalse(eval_expr("amount in [1, 2, 3]", {"amount": 9}))
        self.assertTrue(eval_expr("amount not in [1, 2, 3]", {"amount": 9}))

    def test_in_against_a_missing_field_raises_exprerror_not_a_bare_typeerror(self):
        # desk-review finding: "x in y" where y is a missing (None) field used
        # to raise an uncaught TypeError instead of this module's own ExprError.
        with self.assertRaises(ExprError):
            eval_expr("x in y", {"x": 1})
        with self.assertRaises(ExprError):
            eval_expr("x not in y", {"x": 1})

    def test_in_against_a_non_container_value_raises_exprerror(self):
        with self.assertRaises(ExprError):
            eval_expr("x in y", {"x": 1, "y": 5})

    def test_chained_comparison_is_refused(self):
        with self.assertRaises(ExprError):
            eval_expr("0 < amount < 10", {"amount": 5})


class BooleanCombinators(unittest.TestCase):
    def test_and_or_not(self):
        self.assertTrue(eval_expr("a and b", {"a": True, "b": True}))
        self.assertFalse(eval_expr("a and b", {"a": True, "b": False}))
        self.assertTrue(eval_expr("a or b", {"a": False, "b": True}))
        self.assertFalse(eval_expr("not a", {"a": True}))


class Arithmetic(unittest.TestCase):
    def test_basic_ops(self):
        self.assertEqual(eval_expr("a + b", {"a": 2, "b": 3}), 5)
        self.assertEqual(eval_expr("a - b", {"a": 2, "b": 3}), -1)
        self.assertEqual(eval_expr("a * 2", {"a": 3}), 6)
        self.assertEqual(eval_expr("a / 2", {"a": 10}), 5)
        self.assertEqual(eval_expr("-a", {"a": 3}), -3)

    def test_threshold_referencing_another_metric(self):
        self.assertTrue(eval_expr("cancellation_count <= conversation_count * 0.5",
                                   {"cancellation_count": 4, "conversation_count": 10}))
        self.assertFalse(eval_expr("cancellation_count <= conversation_count * 0.5",
                                    {"cancellation_count": 6, "conversation_count": 10}))

    def test_arithmetic_over_a_missing_field_is_an_error(self):
        with self.assertRaises(ExprError):
            eval_expr("a + 1", {})

    def test_arithmetic_over_incompatible_types_raises_exprerror_not_typeerror(self):
        # claude-security finding, this job: a sealed record's field can be
        # any JSON scalar type -- "amount": "n/a" where a spec expects a
        # number used to crash with a bare TypeError.
        with self.assertRaises(ExprError):
            eval_expr("a + 1", {"a": "n/a"})
        with self.assertRaises(ExprError):
            eval_expr("a / 2", {"a": "n/a"})

    def test_ordering_over_incompatible_types_raises_exprerror_not_typeerror(self):
        with self.assertRaises(ExprError):
            eval_expr("a < 1", {"a": "n/a"})
        with self.assertRaises(ExprError):
            eval_expr("a >= 1", {"a": "n/a"})

    def test_unary_minus_over_a_non_numeric_value_raises_exprerror(self):
        with self.assertRaises(ExprError):
            eval_expr("-a", {"a": "n/a"})


class Refusals(unittest.TestCase):
    def test_calls_are_refused(self):
        with self.assertRaises(ExprError):
            eval_expr("len([1,2,3])", {})

    def test_attribute_access_is_refused(self):
        with self.assertRaises(ExprError):
            eval_expr("a.b", {"a": {"b": 1}})

    def test_subscript_is_refused(self):
        with self.assertRaises(ExprError):
            eval_expr("a[0]", {"a": [1, 2]})

    def test_not_an_expression_at_all(self):
        with self.assertRaises(ExprError):
            eval_expr("import os", {})

    def test_lambda_is_refused(self):
        with self.assertRaises(ExprError):
            eval_expr("(lambda: 1)()", {})


class RecordProblemsVersusSpecMistakes(unittest.TestCase):
    """A value the row carries is a record problem (RecordValueError, naming the field and value);
    an expression that fails on its own literals or grammar is a spec mistake (plain ExprError)."""

    def record_error(self, expr, row):
        with self.assertRaises(RecordValueError) as cm:
            eval_expr(expr, row)
        return cm.exception

    def test_null_arithmetic_and_ordering_name_the_field(self):
        e = self.record_error("n + 1", {"n": None})
        self.assertEqual((e.field, e.value), ("n", None))
        self.assertEqual(self.record_error("n > 1", {"n": None}).field, "n")

    def test_incompatible_types_name_the_field_and_value(self):
        e = self.record_error("n > 1", {"n": "bad"})
        self.assertEqual((e.field, e.value), ("n", "bad"))
        self.assertEqual(self.record_error("n * 2.5 + m", {"n": 1, "m": [1]}).field, "m")

    def test_string_percent_is_incompatible_not_formatting(self):
        self.assertEqual(self.record_error("n % 2", {"n": "%"}).field, "n")
        self.assertEqual(self.record_error("n % 2", {"n": "%s"}).field, "n")

    def test_division_by_a_zero_that_comes_from_a_field(self):
        e = self.record_error("a / (d - d)", {"a": 1, "d": 3})
        self.assertEqual((e.field, e.value, e.derived), ("d", 0, True))  # d is 3: the zero is what d - d computes
        e = self.record_error("a % d", {"a": 1, "d": 0})
        self.assertEqual((e.field, e.value, e.derived), ("d", 0, False))

    def test_non_container_in(self):
        self.assertEqual(self.record_error("x in y", {"x": 1, "y": 5}).field, "y")

    def test_literal_only_mistakes_stay_spec_errors(self):
        for expr in ("1 / 0", "1 % 0", "'a' > 1", "None + 1", "1 in 5"):
            with self.assertRaises(ExprError) as cm:
                eval_expr(expr, {})
            self.assertNotIsInstance(cm.exception, RecordValueError, expr)

    def test_missing_field_is_still_missing_field(self):
        with self.assertRaises(MissingField):
            eval_expr("n + 1", {})


class CheckExpr(unittest.TestCase):
    def test_returns_the_names_read(self):
        self.assertEqual(check_expr("a / b + a"), ["a", "b"])

    def test_refuses_what_eval_refuses_on_grammar_alone(self):
        for expr in ("count ** 2", "a < b < c", "f(x)", "x.y", "x[0]", "+n", "a if b else c", "a +"):
            with self.assertRaises(ExprError, msg=expr):
                check_expr(expr)

    def test_accepts_a_zero_divisor_that_only_evaluation_can_judge(self):
        self.assertEqual(check_expr("1 / count"), ["count"])


if __name__ == "__main__":
    unittest.main()
