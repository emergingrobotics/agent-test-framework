use std::process::Command;
use std::time::{Duration, Instant};

const PI1000: &str = include_str!("pi1000.txt");

fn want(n: usize) -> String {
    format!("{}\n", &PI1000.trim()[..2 + n])
}

fn run(args: &[&str]) -> (i32, String, String, Duration) {
    let t = Instant::now();
    let out = Command::new(env!("CARGO_BIN_EXE_pi")).args(args).output().expect("run pi");
    (
        out.status.code().unwrap_or(-1),
        String::from_utf8_lossy(&out.stdout).into_owned(),
        String::from_utf8_lossy(&out.stderr).into_owned(),
        t.elapsed(),
    )
}

#[test]
fn oracle_default_is_50() {
    let (code, out, _, _) = run(&[]);
    assert_eq!(code, 0);
    assert_eq!(out, want(50));
}

#[test]
fn oracle_one_digit() {
    let (code, out, _, _) = run(&["1"]);
    assert_eq!(code, 0);
    assert_eq!(out, "3.1\n");
}

#[test]
fn oracle_truncates_not_rounds() {
    // For N=7 the next digit is 5, so rounding would print 3.1415927.
    let (_, out, _, _) = run(&["5"]);
    assert_eq!(out, "3.14159\n");
    let (_, out, _, _) = run(&["7"]);
    assert_eq!(out, "3.1415926\n");
}

#[test]
fn oracle_hundred() {
    let (code, out, _, _) = run(&["100"]);
    assert_eq!(code, 0);
    assert_eq!(out, want(100));
}

#[test]
fn oracle_run_of_nines() {
    // pi has six 9s at decimals 762..767 (the Feynman point): spigot carry bugs show here.
    for n in [761usize, 762, 765, 767, 768, 770] {
        let (_, out, _, _) = run(&[&n.to_string()]);
        assert_eq!(out, want(n), "N={n}");
    }
}

#[test]
fn oracle_thousand_fast() {
    let (code, out, _, took) = run(&["1000"]);
    assert_eq!(code, 0);
    assert_eq!(out, want(1000));
    assert!(took < Duration::from_secs(5), "pi 1000 took {took:?}");
}

#[test]
fn oracle_rejects_bad_args() {
    for args in [vec!["0"], vec!["1001"], vec!["abc"], vec!["-5"], vec!["10", "20"]] {
        let (code, out, err, _) = run(&args);
        assert_eq!(code, 2, "args {args:?}");
        assert!(out.is_empty(), "args {args:?}: stdout must be empty, got {out:?}");
        assert!(!err.is_empty(), "args {args:?}: want an error on stderr");
    }
}
