public class Bench {
    static double run(double n) { double total = 0, i = 0; while (i < n) { total = total + i; i = i + 1; } return total; }
    static double fib(double n) { return n < 2 ? n : fib(n - 1) + fib(n - 2); }
    public static void main(String[] args) {
        long s = System.nanoTime();
        double r = args[0].equals("loop") ? run(20_000_000) : fib(30);
        System.out.printf("%.0f%n", r);
    }
}
