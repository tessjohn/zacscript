use std::collections::HashMap;
use std::hint::black_box;
struct Point { x: i64, y: i64 }
impl Point { fn sum(&self) -> i64 { self.x + self.y } }
fn fib(n: i64) -> i64 { if n < 2 { n } else { fib(n - 1) + fib(n - 2) } }
fn main() {
    let a: String = std::env::args().nth(1).unwrap();
    match a.as_str() {
        "fib" => println!("{}", fib(black_box(30))),
        "loop" => { let mut t: i64 = 0; let n = black_box(20000000i64); let mut i = 0; while i < n { t += i; i += 1; } println!("{}", t) }
        "map" => { let mut m = HashMap::new(); for i in 0..1000000i64 { m.insert(i, i * 2); } let mut s = 0i64; for i in 0..1000000i64 { s += m[&i]; } println!("{}", s) }
        "objects" => { let mut t = 0i64; for i in 0..2000000i64 { let p = black_box(Box::new(Point { x: i, y: 1 })); t += p.sum(); } println!("{}", t) }
        "strings" => {
            let mut s = String::new();
            for _ in 0..20000 { s = s + "x"; }
            let mut xs: Vec<&str> = Vec::new();
            for _ in 0..20000 { xs.push(&s); }
            assert_eq!(xs[19999], "x".repeat(20000));
            println!("{}", xs.len());
        }
        _ => {}
    }
}
