package local.jarvis;
import android.content.Context;
import android.media.session.MediaSessionManager;
import android.media.session.MediaController;
import android.media.session.PlaybackState;
import android.os.Looper;
import android.os.SystemClock;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.util.ArrayList;
import java.util.List;

/** app_process on this station. No listener registration, shell calls or media keys. */
public final class Control {
    private static final class Bound implements Selector.Session {
        private final MediaController controller;
        Bound(MediaController c) { controller = c; }
        public String tag() { return controller.getTag(); }
        public String owner() { return controller.getPackageName(); }
        public void pause() { controller.getTransportControls().pause(); }
        public void next() { controller.getTransportControls().skipToNext(); }
        public void previous() { controller.getTransportControls().skipToPrevious(); }
    }
    private static void reply(String s) {
        System.out.println("JCTRL1 " + s);
        System.out.flush();
    }
    private static Context systemContext() throws Exception {
        if (Looper.getMainLooper() == null) Looper.prepareMainLooper();
        Class<?> cls = Class.forName("android.app.ActivityThread");
        Object thread = cls.getMethod("systemMain").invoke(null);
        return (Context) cls.getMethod("getSystemContext").invoke(thread);
    }
    public static void main(String[] args) {
        if (args.length != 1 || !"pipe".equals(args[0])) { reply("INVALID"); return; }
        try {
            // The input is a private pipe, closed automatically when the parent goes away.
            Context context = systemContext();
            MediaSessionManager manager = (MediaSessionManager) context.getSystemService(Context.MEDIA_SESSION_SERVICE);
            if (manager == null) { reply("UNAVAILABLE"); return; }
            BufferedReader in = new BufferedReader(new InputStreamReader(System.in,"US-ASCII"),128);
            reply("READY");
            for (String action; (action=in.readLine())!=null;) {
                if (!("probe".equals(action) || "pause".equals(action) ||
                     "next".equals(action) || "previous".equals(action))) { reply("INVALID"); return; }
                run(manager,action);
            }
        } catch (Throwable unavailable) { reply("UNAVAILABLE"); }
    }
    private static void run(MediaSessionManager manager, String action) {
        boolean attempted = false;
        String step = "sessions";
        try {
            long t1 = SystemClock.elapsedRealtime();
            List<MediaController> active = manager.getActiveSessions(null);
            List<Bound> sessions = new ArrayList<>(active.size());
            for (MediaController c : active) sessions.add(new Bound(c));
            step = "unique";
            Bound selected = (Bound) Selector.unique(sessions);
            long t2 = SystemClock.elapsedRealtime();
            if (selected == null) {
                reply("REJECT");
                return;
            }
            step = "transport";
            if (selected.controller.getTransportControls() == null) {
                reply("REJECT");
                return;
            }
            if ("probe".equals(action)) {
                PlaybackState ps = selected.controller.getPlaybackState();
                long flags = ps == null ? 0 : ps.getActions();
                reply("PROBE unique=1 tag=" + Selector.TAG + " package=" + Selector.PKG
                    + " state=" + (ps == null ? -1 : ps.getState())
                    + " capabilities=" + (flags & (PlaybackState.ACTION_PAUSE | PlaybackState.ACTION_SKIP_TO_NEXT | PlaybackState.ACTION_SKIP_TO_PREVIOUS))
                    + " select_ms=" + (t2-t1));
                return;
            }
            // Retain the exact selected controller, including its Binder token.
            attempted = true;
            Selector.send(selected,action);
            reply("SENT");
        } catch (Throwable ex) {
            // Never disclose controller metadata or exception messages.
            reply(attempted ? "UNCERTAIN" : "UNAVAILABLE " + step + " " + ex.getClass().getSimpleName());
        }
    }
}
