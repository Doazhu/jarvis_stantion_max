package local.jarvis;
/** Only select from a fresh snapshot. Never fall back to the default media session. */
final class Selector {
    static final String TAG = "spotify-android-tv-media-session";
    static final String PKG = "com.spotify.tv.android";
    interface Session {
        String tag();
        String owner();
        void pause();
        void next();
        void previous();
    }
    static Session unique(Iterable<? extends Session> entries) {
        Session selected = null;
        for (Session entry: entries) {
            // An unidentifiable entry prevents proving uniqueness.
            if (entry == null) return null;
            String name = entry.tag();
            if (name == null) return null;
            if (!TAG.equals(name)) continue;
            if (selected != null || !PKG.equals(entry.owner())) return null;
            selected = entry;
        }
        return selected;
    }
    static void send(Session s, String action) {
        if (s == null) throw new IllegalArgumentException();
        switch (action) {
            case "pause": s.pause(); break;
            case "next": s.next(); break;
            case "previous": s.previous(); break;
            default: throw new IllegalArgumentException();
        }
    }
}
