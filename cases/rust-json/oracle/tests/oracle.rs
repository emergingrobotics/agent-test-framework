use minijson::{parse, to_string, Value};

fn ok(s: &str) -> Value {
    parse(s).unwrap_or_else(|e| panic!("{s:?} should parse, got {e:?}"))
}

fn bad(cases: &[&str]) {
    for s in cases {
        assert!(parse(s).is_err(), "{s:?} should be rejected, got {:?}", parse(s));
    }
}

fn canon(s: &str) -> String {
    to_string(&ok(s))
}

#[test]
fn oracle_scalars() {
    assert_eq!(ok("null"), Value::Null);
    assert_eq!(ok("true"), Value::Bool(true));
    assert_eq!(ok("false"), Value::Bool(false));
    assert_eq!(ok("0"), Value::Number(0.0));
    assert_eq!(ok("-12.5e2"), Value::Number(-1250.0));
    assert_eq!(ok("\"hi\""), Value::String("hi".into()));
}

#[test]
fn oracle_structures() {
    assert_eq!(ok("[]"), Value::Array(vec![]));
    assert_eq!(ok("{}"), Value::Object(vec![]));
    assert_eq!(
        ok(r#"{"b":[1,{"c":null}],"a":true}"#),
        Value::Object(vec![
            ("b".into(), Value::Array(vec![Value::Number(1.0), Value::Object(vec![("c".into(), Value::Null)])])),
            ("a".into(), Value::Bool(true)),
        ])
    );
}

#[test]
fn oracle_whitespace() {
    assert_eq!(ok(" \t\r\n[ 1 , 2 ]\n "), Value::Array(vec![Value::Number(1.0), Value::Number(2.0)]));
    bad(&["\u{c}1", "[1,\u{b}2]", "\u{a0}1", "1\u{0}"]);
}

#[test]
fn oracle_number_grammar_accepts() {
    for s in ["0", "-0", "1", "-1", "10", "0.5", "1.25", "1e5", "1E5", "1e+5", "1e-5", "1.5e-3", "-0.0e0", "123456789"] {
        ok(s);
    }
}

#[test]
fn oracle_number_grammar_rejects() {
    bad(&["01", "-01", "+1", ".5", "5.", "-", "1e", "1e+", "1.e5", "0x10", "NaN", "Infinity", "-Infinity", "1_000", "--1", "1.2.3"]);
}

#[test]
fn oracle_number_range() {
    bad(&["1e400", "-1e400"]);
    assert_eq!(ok("1e-400"), Value::Number(0.0));
    assert_eq!(ok("1.7976931348623157e308"), Value::Number(f64::MAX));
}

#[test]
fn oracle_string_escapes() {
    assert_eq!(ok(r#""a\"b\\c\/d\b\f\n\r\t""#), Value::String("a\"b\\c/d\u{8}\u{c}\n\r\t".into()));
    assert_eq!(ok(r#""Aéé中""#), Value::String("Aéé中".into()));
    assert_eq!(ok(r#""\u0000""#), Value::String("\u{0}".into()));
    bad(&[r#""\x41""#, r#""\'""#, r#""\u12""#, r#""\u12G4""#, r#""\""#, r#""abc"#, "\"\\", r#""\U0041""#]);
}

#[test]
fn oracle_surrogates() {
    assert_eq!(ok(r#""😀""#), Value::String("😀".into()));
    assert_eq!(ok(r#""𝄞""#), Value::String("𝄞".into()));
    bad(&[r#""\ud83d""#, r#""\ud83dx""#, r#""\ude00""#, r#""\ud83dA""#, r#""\ud83d\ud83d""#, r#""\ude00\ud83d""#]);
}

#[test]
fn oracle_raw_control_chars() {
    bad(&["\"a\nb\"", "\"tab\there\"", "\"\u{1f}\"", "\"\u{0}\""]);
    // DEL and non-ASCII are fine raw
    assert_eq!(ok("\"\u{7f}é😀\""), Value::String("\u{7f}é😀".into()));
}

#[test]
fn oracle_literals() {
    bad(&["True", "NULL", "nul", "nulll", "truefalse", "fals", "t"]);
}

#[test]
fn oracle_structure_errors() {
    bad(&[
        "", " ", "[", "]", "[1,]", "[,1]", "[1 2]", "{", "{\"a\"}", "{\"a\":}", "{\"a\":1,}", "{,}",
        "{a:1}", "{'a':1}", "{\"a\" 1}", "{1:1}", "[1]]", "{}}", "[1] x", "1 2", "//c\n1", "/*c*/1", "['a']",
    ]);
}

#[test]
fn oracle_duplicate_keys() {
    bad(&[r#"{"a":1,"a":2}"#, r#"{"a":1,"b":2,"a":3}"#, r#"{"a":1,"a":2}"#]);
    ok(r#"{"a":{"a":1},"b":{"a":2}}"#);
    ok(r#"{"a":1,"A":2}"#);
}

#[test]
fn oracle_depth_limit() {
    let deep = |n: usize| format!("{}{}", "[".repeat(n), "]".repeat(n));
    ok(&deep(128));
    bad(&[&deep(129)]);
    let objs = |n: usize| format!("{}1{}", "{\"k\":".repeat(n), "}".repeat(n));
    ok(&objs(128));
    bad(&[&objs(129)]);
    let mixed = format!("{}1{}", "[{\"k\":".repeat(64), "}]".repeat(64));
    ok(&mixed);
}

#[test]
fn oracle_no_stack_overflow() {
    // Must fail cleanly (not abort) on hostile nesting.
    let s = "[".repeat(1_000_000);
    assert!(parse(&s).is_err());
    let s = "{\"a\":".repeat(200_000);
    assert!(parse(&s).is_err());
}

#[test]
fn oracle_canonical_output() {
    assert_eq!(canon(" { \"b\" : [ 1 , 2.5 , null ] , \"a\" : { } } "), r#"{"b":[1,2.5,null],"a":{}}"#);
    assert_eq!(canon("[true,false,[]]"), "[true,false,[]]");
}

#[test]
fn oracle_canonical_numbers() {
    let cases = [
        ("1.0", "1"), ("-0", "0"), ("-0.0", "0"), ("1e2", "100"), ("-12.5e1", "-125"),
        ("0.1", "0.1"), ("1.5e-7", "0.00000015"), ("999999999999999", "999999999999999"),
        ("1e15", "1000000000000000"), ("12345678901234567890", "12345678901234567000"),
        ("2.5e300", &format!("{}", 2.5e300_f64)), ("3.14159", "3.14159"),
    ];
    for (input, want) in cases {
        assert_eq!(canon(input), want, "input {input}");
    }
}

#[test]
fn oracle_canonical_strings() {
    assert_eq!(canon(r#""a/b""#), r#""a/b""#);
    assert_eq!(canon(r#""é😀""#), "\"é😀\"");
    assert_eq!(canon(r#""q\"b\\""#), r#""q\"b\\""#);
    assert_eq!(canon(r#""\b\f\n\r\t""#), r#""\b\f\n\r\t""#);
    assert_eq!(canon(r#""\u0001\u001F\u0000\u007f""#), "\"\\u0001\\u001f\\u0000\u{7f}\"");
    let v = Value::Object(vec![("k\n".into(), Value::String("\u{1}".into()))]);
    assert_eq!(to_string(&v), r#"{"k\n":"\u0001"}"#);
}

#[test]
fn oracle_roundtrip() {
    let docs = [
        r#"{"name":"widget","tags":["a","b"],"dims":{"w":2.5,"h":-3},"ok":true,"none":null}"#,
        r#"[[[]],[{}],{"":""},"\\\"",0.001,-1e-7]"#,
    ];
    for d in docs {
        let v = ok(d);
        let s = to_string(&v);
        assert_eq!(ok(&s), v, "round trip of {d}");
        assert_eq!(to_string(&ok(&s)), s, "canonical form is a fixed point for {d}");
    }
}
