class Point { constructor(x, y) { this.x = x; this.y = y; } sum() { return this.x + this.y; } }
let t = 0;
for (let i = 0; i < 2000000; i++) { const p = new Point(i, 1); t += p.sum(); }
console.log(t);
