use std::process::exit;

/// Big fixed-point number in base 1e9, most significant limb first.
const BASE: u64 = 1_000_000_000;

fn div_small(a: &[u32], d: u64) -> Vec<u32> {
    let mut out = Vec::with_capacity(a.len());
    let mut rem = 0u64;
    for &limb in a {
        let cur = rem * BASE + limb as u64;
        out.push((cur / d) as u32);
        rem = cur % d;
    }
    out
}

fn add(a: &mut [u32], b: &[u32]) {
    let mut carry = 0u64;
    for i in (0..a.len()).rev() {
        let s = a[i] as u64 + b[i] as u64 + carry;
        a[i] = (s % BASE) as u32;
        carry = s / BASE;
    }
}

fn sub(a: &mut [u32], b: &[u32]) {
    let mut borrow = 0i64;
    for i in (0..a.len()).rev() {
        let mut s = a[i] as i64 - b[i] as i64 - borrow;
        borrow = 0;
        if s < 0 {
            s += BASE as i64;
            borrow = 1;
        }
        a[i] = s as u32;
    }
}

fn is_zero(a: &[u32]) -> bool {
    a.iter().all(|&x| x == 0)
}

/// atan(1/x) scaled so limb 0 holds the integer part.
fn atan_inv(x: u64, limbs: usize) -> Vec<u32> {
    let mut unity = vec![0u32; limbs];
    unity[0] = 1;
    let mut term = div_small(&unity, x);
    let mut sum = vec![0u32; limbs];
    let mut k = 1u64;
    let mut positive = true;
    while !is_zero(&term) {
        let t = div_small(&term, k);
        if positive { add(&mut sum, &t) } else { sub(&mut sum, &t) }
        positive = !positive;
        term = div_small(&term, x * x);
        k += 2;
    }
    sum
}

fn pi(n: usize) -> String {
    let limbs = n / 9 + 4;
    let mut a = atan_inv(5, limbs);
    let b = atan_inv(239, limbs);
    // pi = 16 a - 4 b, done as repeated adds to stay in unsigned limbs
    let a1 = a.clone();
    for _ in 0..15 { add(&mut a, &a1); }
    for _ in 0..4 { sub(&mut a, &b); }
    let mut s = a[0].to_string();
    s.push('.');
    for limb in &a[1..] {
        s.push_str(&format!("{limb:09}"));
    }
    s.truncate(2 + n);
    s
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let n = match args.as_slice() {
        [] => 50,
        [a] => match a.parse::<usize>() {
            Ok(n) if (1..=1000).contains(&n) => n,
            _ => { eprintln!("usage: pi [N], 1 <= N <= 1000"); exit(2) }
        },
        _ => { eprintln!("usage: pi [N], 1 <= N <= 1000"); exit(2) }
    };
    println!("{}", pi(n));
}
