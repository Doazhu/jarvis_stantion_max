package local.jarvis;
import java.util.Arrays;

public final class SelectorTest {
    static final class Fake implements Selector.Session {
        String tag, owner;
        int n, p, b;
        Fake(String t, String o) { tag=t; owner=o; }
        public String owner() { return owner; }
        public String tag() { return tag; }
        public void pause() { p++; }
        public void next() { n++; }
        public void previous() { b++; }
    }
    static void check(boolean ok) { if (!ok) throw new AssertionError(); }
    static void pick(Fake exp, Fake... sessions) {
        check(Selector.unique(Arrays.asList(sessions)) == exp);
    }
    public static void main(String[] args) {
        Fake s = new Fake(Selector.TAG, Selector.PKG);
        Fake y = new Fake("DefaultMediaSession", "com.yandex.io.sdk");
        Fake w = new Fake(Selector.TAG,"com.yandex.io.sdk");
        Fake d = new Fake(Selector.TAG, Selector.PKG);
        pick(null); pick(null,y); pick(null,w); pick(null,w,s); pick(null,s,w);
        pick(null,s,d); pick(null,d,s); pick(null,s,null); pick(null,new Fake(null,"bad"),s);
        pick(null,new Fake("other",Selector.PKG)); pick(s,y,s); pick(s,s,y);
        for (String action : new String[]{"next","previous","pause"})
            Selector.send(Selector.unique(Arrays.asList(y,s)),action);
        try { Selector.send(s,"toggle"); throw new AssertionError(); }
        catch (IllegalArgumentException expected) {}
        check(s.p==1 && s.n==1 && s.b==1);
        check(y.p+y.n+y.b+w.p+w.n+w.b+d.p+d.n+d.b==0);
        System.out.println("selector=12/12 pause=1 next=1 previous=1 other=0 invalid=blocked");
    }
}
