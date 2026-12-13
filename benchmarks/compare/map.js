const m = new Map();
for (let i = 0; i < 1000000; i++) m.set(i, i * 2);
let s = 0;
for (let i = 0; i < 1000000; i++) s += m.get(i);
console.log(s);
