//! Integer expression evaluator.
use std::collections::HashMap;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Error {
    UnexpectedChar { pos: usize, ch: char },
    UnexpectedToken { pos: usize },
    UnexpectedEnd,
    UnknownVariable(String),
    DivisionByZero,
    NegativeExponent,
    Overflow,
}

#[derive(Debug, Clone, PartialEq)]
enum Tok {
    Int(String),
    Ident(String),
    Op(char),
}

fn lex(src: &str) -> Result<Vec<(usize, Tok)>, Error> {
    let mut out = Vec::new();
    let mut it = src.char_indices().peekable();
    while let Some(&(i, c)) = it.peek() {
        if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
            it.next();
        } else if c.is_ascii_digit() {
            let mut s = String::new();
            while let Some(&(_, d)) = it.peek() {
                if !d.is_ascii_digit() { break; }
                s.push(d);
                it.next();
            }
            out.push((i, Tok::Int(s)));
        } else if c.is_ascii_alphabetic() || c == '_' {
            let mut s = String::new();
            while let Some(&(_, d)) = it.peek() {
                if !(d.is_ascii_alphanumeric() || d == '_') { break; }
                s.push(d);
                it.next();
            }
            out.push((i, Tok::Ident(s)));
        } else if "+-*/%^()".contains(c) {
            out.push((i, Tok::Op(c)));
            it.next();
        } else {
            return Err(Error::UnexpectedChar { pos: i, ch: c });
        }
    }
    Ok(out)
}

enum Node {
    Int(String),
    Var(String),
    Neg(Box<Node>),
    Bin(char, Box<Node>, Box<Node>),
}

struct Parser {
    toks: Vec<(usize, Tok)>,
    i: usize,
}

impl Parser {
    fn peek_op(&self) -> Option<char> {
        match self.toks.get(self.i) {
            Some((_, Tok::Op(c))) => Some(*c),
            _ => None,
        }
    }
    fn expr(&mut self) -> Result<Node, Error> {
        let mut l = self.term()?;
        while let Some(op @ ('+' | '-')) = self.peek_op() {
            self.i += 1;
            l = Node::Bin(op, Box::new(l), Box::new(self.term()?));
        }
        Ok(l)
    }
    fn term(&mut self) -> Result<Node, Error> {
        let mut l = self.unary()?;
        while let Some(op @ ('*' | '/' | '%')) = self.peek_op() {
            self.i += 1;
            l = Node::Bin(op, Box::new(l), Box::new(self.unary()?));
        }
        Ok(l)
    }
    fn unary(&mut self) -> Result<Node, Error> {
        if self.peek_op() == Some('-') {
            self.i += 1;
            return Ok(Node::Neg(Box::new(self.unary()?)));
        }
        self.power()
    }
    fn power(&mut self) -> Result<Node, Error> {
        let base = self.atom()?;
        if self.peek_op() == Some('^') {
            self.i += 1;
            return Ok(Node::Bin('^', Box::new(base), Box::new(self.unary()?)));
        }
        Ok(base)
    }
    fn atom(&mut self) -> Result<Node, Error> {
        let Some((pos, t)) = self.toks.get(self.i).cloned() else {
            return Err(Error::UnexpectedEnd);
        };
        self.i += 1;
        match t {
            Tok::Int(s) => Ok(Node::Int(s)),
            Tok::Ident(s) => Ok(Node::Var(s)),
            Tok::Op('(') => {
                let e = self.expr()?;
                match self.toks.get(self.i) {
                    Some((_, Tok::Op(')'))) => { self.i += 1; Ok(e) }
                    Some((p, _)) => Err(Error::UnexpectedToken { pos: *p }),
                    None => Err(Error::UnexpectedEnd),
                }
            }
            Tok::Op(_) => Err(Error::UnexpectedToken { pos }),
        }
    }
}

fn ev(n: &Node, vars: &HashMap<String, i64>) -> Result<i64, Error> {
    match n {
        Node::Int(s) => s.parse::<i64>().map_err(|_| Error::Overflow),
        Node::Var(s) => vars.get(s).copied().ok_or_else(|| Error::UnknownVariable(s.clone())),
        Node::Neg(x) => ev(x, vars)?.checked_neg().ok_or(Error::Overflow),
        Node::Bin(op, a, b) => {
            let a = ev(a, vars)?;
            let b = ev(b, vars)?;
            match op {
                '+' => a.checked_add(b).ok_or(Error::Overflow),
                '-' => a.checked_sub(b).ok_or(Error::Overflow),
                '*' => a.checked_mul(b).ok_or(Error::Overflow),
                '/' | '%' => {
                    if b == 0 { return Err(Error::DivisionByZero); }
                    let r = if *op == '/' { a.checked_div(b) } else { a.checked_rem(b) };
                    r.ok_or(Error::Overflow)
                }
                '^' => {
                    if b < 0 { return Err(Error::NegativeExponent); }
                    let e = u32::try_from(b);
                    match e {
                        Ok(e) => a.checked_pow(e).ok_or(Error::Overflow),
                        // huge exponent: only 0, 1 and -1 survive
                        Err(_) => match a {
                            0 => Ok(0),
                            1 => Ok(1),
                            -1 => Ok(if b % 2 == 0 { 1 } else { -1 }),
                            _ => Err(Error::Overflow),
                        },
                    }
                }
                _ => unreachable!(),
            }
        }
    }
}

pub fn eval(src: &str, vars: &HashMap<String, i64>) -> Result<i64, Error> {
    let toks = lex(src)?;
    let mut p = Parser { toks, i: 0 };
    let root = p.expr()?;
    if let Some((pos, _)) = p.toks.get(p.i) {
        return Err(Error::UnexpectedToken { pos: *pos });
    }
    ev(&root, vars)
}
