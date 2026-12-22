use calc::{eval, Error};
use std::collections::HashMap;

fn e(s: &str) -> Result<i64, Error> {
    eval(s, &HashMap::new())
}

fn with(s: &str, vs: &[(&str, i64)]) -> Result<i64, Error> {
    let m: HashMap<String, i64> = vs.iter().map(|(k, v)| (k.to_string(), *v)).collect();
    eval(s, &m)
}

#[test]
fn oracle_literals_and_whitespace() {
    assert_eq!(e("42"), Ok(42));
    assert_eq!(e("  7\t"), Ok(7));
    assert_eq!(e("\n1\n+\n2\n"), Ok(3));
    assert_eq!(e("007"), Ok(7));
}

#[test]
fn oracle_precedence_and_associativity() {
    assert_eq!(e("1 + 2 * 3"), Ok(7));
    assert_eq!(e("(1 + 2) * 3"), Ok(9));
    assert_eq!(e("10 - 4 - 3"), Ok(3));
    assert_eq!(e("100 / 10 / 5"), Ok(2));
    assert_eq!(e("2 * 3 % 4"), Ok(2));
    assert_eq!(e("2 ^ 3 ^ 2"), Ok(512));
    assert_eq!(e("(2 ^ 3) ^ 2"), Ok(64));
}

#[test]
fn oracle_unary_minus() {
    assert_eq!(e("-2 ^ 2"), Ok(-4));
    assert_eq!(e("(-2) ^ 2"), Ok(4));
    assert_eq!(e("--3"), Ok(3));
    assert_eq!(e("2 * -3"), Ok(-6));
    assert_eq!(e("2 - -3"), Ok(5));
    assert_eq!(e("2 ^ -(-3)"), Ok(8));
    assert_eq!(e("-(1 + 2)"), Ok(-3));
}

#[test]
fn oracle_division_semantics() {
    assert_eq!(e("7 / 2"), Ok(3));
    assert_eq!(e("-7 / 2"), Ok(-3));
    assert_eq!(e("7 % -3"), Ok(1));
    assert_eq!(e("-7 % 3"), Ok(-1));
    assert_eq!(e("1 / 0"), Err(Error::DivisionByZero));
    assert_eq!(e("1 % (2 - 2)"), Err(Error::DivisionByZero));
}

#[test]
fn oracle_powers() {
    assert_eq!(e("0 ^ 0"), Ok(1));
    assert_eq!(e("5 ^ 0"), Ok(1));
    assert_eq!(e("2 ^ 62"), Ok(1 << 62));
    assert_eq!(e("2 ^ 63"), Err(Error::Overflow));
    assert_eq!(e("2 ^ -1"), Err(Error::NegativeExponent));
    assert_eq!(e("1 ^ 9999999999"), Ok(1));
    assert_eq!(e("(-1) ^ 9999999999"), Ok(-1));
    assert_eq!(e("(-2) ^ 63"), Ok(i64::MIN));
}

#[test]
fn oracle_variables() {
    assert_eq!(with("x * x + y", &[("x", 3), ("y", -1)]), Ok(8));
    assert_eq!(with("_a1 + B_2", &[("_a1", 1), ("B_2", 2)]), Ok(3));
    assert_eq!(with("x + zz", &[("x", 1)]), Err(Error::UnknownVariable("zz".into())));
}

#[test]
fn oracle_overflow() {
    assert_eq!(e("9223372036854775807"), Ok(i64::MAX));
    assert_eq!(e("9223372036854775807 + 1"), Err(Error::Overflow));
    assert_eq!(e("9223372036854775808"), Err(Error::Overflow));
    assert_eq!(e("-9223372036854775808"), Err(Error::Overflow));
    assert_eq!(e("-9223372036854775807 - 1"), Ok(i64::MIN));
    assert_eq!(e("(-9223372036854775807 - 1) / -1"), Err(Error::Overflow));
    assert_eq!(e("-(-9223372036854775807 - 1)"), Err(Error::Overflow));
    assert_eq!(e("3037000500 * 3037000500"), Err(Error::Overflow));
}

#[test]
fn oracle_unexpected_char() {
    assert_eq!(e("1 + $"), Err(Error::UnexpectedChar { pos: 4, ch: '$' }));
    assert_eq!(e("1.5"), Err(Error::UnexpectedChar { pos: 1, ch: '.' }));
    assert_eq!(e("é + 1"), Err(Error::UnexpectedChar { pos: 0, ch: 'é' }));
    // byte offsets, not char offsets: the 'é' is 2 bytes
    assert_eq!(e("(é)"), Err(Error::UnexpectedChar { pos: 1, ch: 'é' }));
    assert_eq!(e("x + 1 # comment"), Err(Error::UnexpectedChar { pos: 6, ch: '#' }));
}

#[test]
fn oracle_lex_error_beats_parse_error() {
    // the lexer error at 6 is reported, not the parse error at 2
    assert_eq!(e("1 ) ( @"), Err(Error::UnexpectedChar { pos: 6, ch: '@' }));
}

#[test]
fn oracle_unexpected_end() {
    assert_eq!(e(""), Err(Error::UnexpectedEnd));
    assert_eq!(e("   "), Err(Error::UnexpectedEnd));
    assert_eq!(e("1 +"), Err(Error::UnexpectedEnd));
    assert_eq!(e("(1 + 2"), Err(Error::UnexpectedEnd));
    assert_eq!(e("-"), Err(Error::UnexpectedEnd));
    assert_eq!(e("2 ^"), Err(Error::UnexpectedEnd));
}

#[test]
fn oracle_unexpected_token() {
    assert_eq!(e("1 2"), Err(Error::UnexpectedToken { pos: 2 }));
    assert_eq!(e("1)"), Err(Error::UnexpectedToken { pos: 1 }));
    assert_eq!(e("* 2"), Err(Error::UnexpectedToken { pos: 0 }));
    assert_eq!(e("1 + * 2"), Err(Error::UnexpectedToken { pos: 4 }));
    assert_eq!(e("()"), Err(Error::UnexpectedToken { pos: 1 }));
    assert_eq!(e("(1 2)"), Err(Error::UnexpectedToken { pos: 3 }));
    assert_eq!(e("x y"), Err(Error::UnexpectedToken { pos: 2 }));
    assert_eq!(e("+1"), Err(Error::UnexpectedToken { pos: 0 }));
}

#[test]
fn oracle_syntax_beats_evaluation() {
    assert_eq!(e("1 / 0 )"), Err(Error::UnexpectedToken { pos: 6 }));
    assert_eq!(e("nope +"), Err(Error::UnexpectedEnd));
}

#[test]
fn oracle_evaluation_left_to_right() {
    assert_eq!(e("1 / 0 + 2 ^ -1"), Err(Error::DivisionByZero));
    assert_eq!(e("2 ^ -1 + 1 / 0"), Err(Error::NegativeExponent));
    assert_eq!(with("a + 1 / 0", &[]), Err(Error::UnknownVariable("a".into())));
}

#[test]
fn oracle_deep_nesting() {
    let s = format!("{}1{}", "(".repeat(500), ")".repeat(500));
    assert_eq!(e(&s), Ok(1));
    let s = format!("{}1", "-".repeat(501));
    assert_eq!(e(&s), Ok(-1));
}
