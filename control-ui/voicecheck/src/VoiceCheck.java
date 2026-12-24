package local.puriso;

import android.content.Context;
import android.media.AudioAttributes;
import android.media.AudioDeviceInfo;
import android.media.AudioFocusRequest;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioTrack;
import android.media.session.MediaController;
import android.media.session.MediaSessionManager;
import android.media.session.PlaybackState;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.Looper;
import android.os.SystemClock;
import java.io.DataInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.security.MessageDigest;
import java.util.concurrent.atomic.AtomicBoolean;

/** Explicit local audio test. Does not change the system volume. Neither Spotify transport calls nor Bluetooth / HDMI switching. */
public final class VoiceCheck {
    static final int MUSIC=AudioManager.STREAM_MUSIC;
    static final int RATE=22050;

    static final String HDMI="/sys/class/amhdmitx/amhdmitx0/hpd_state";
    static final String SP="com.spotify.tv.android";
    static final String TAG="spotify-android-tv-media-session";
    static volatile String stage="init";
    static void event(String s) {System.out.println("elapsed_ms="+SystemClock.elapsedRealtime()+" "+s);System.out.flush();}
    static void require(boolean good,String reason) {
        if(!good) {stage=reason;throw new IllegalStateException();}
    }
    static Context app() throws Exception {
        if(Looper.getMainLooper()==null)Looper.prepareMainLooper();
        Class<?> c=Class.forName("android.app.ActivityThread");
        Object x=c.getMethod("systemMain").invoke(null);
        return (Context)c.getMethod("getSystemContext").invoke(x);
    }
    static boolean disconnected()throws Exception{
        try(FileInputStream f=new FileInputStream(HDMI)){return f.read()=='0';}
    }
    static int spotify(Context ctx) {
        MediaSessionManager sm=(MediaSessionManager)ctx.getSystemService(Context.MEDIA_SESSION_SERVICE);
        int hit=0,state=-1;
        for(MediaController c:sm.getActiveSessions(null)){
            if(!TAG.equals(c.getTag()))continue;
            hit++;
            require(SP.equals(c.getPackageName()),"package");
            PlaybackState p=c.getPlaybackState();state=p==null?-2:p.getState();
        }
        require(hit==1,"unique");
        return state;
    }
    static byte[] read()throws Exception{
        java.io.ByteArrayOutputStream buf=new java.io.ByteArrayOutputStream();
        byte[] tmp=new byte[4096];
        for(int k;(k=System.in.read(tmp))!=-1;){require(buf.size()+k<=44+RATE*14,"length");buf.write(tmp,0,k);}
        byte[] wav=buf.toByteArray();
        require(wav.length>44 && wav.length%2==0,"wav");
        ByteBuffer view=ByteBuffer.wrap(wav).order(ByteOrder.LITTLE_ENDIAN);
        require(view.getInt(0)==0x46464952&&view.getInt(8)==0x45564157 &&
                view.getInt(12)==0x20746d66&&view.getShort(20)==1 &&
                view.getShort(22)==1 &&view.getInt(24)==RATE &&view.getShort(34)==16 &&
                view.getInt(36)==0x61746164&&view.getInt(40)==wav.length-44,"wav_pcm");
        // Guard of 300 ms of digital zero to verify the routed device before the first sample.
        int lead=RATE*3/10;byte[] audio=new byte[lead*2+wav.length-44];
        System.arraycopy(wav,44,audio,lead*2,wav.length-44);
        return audio;
    }
    static boolean speaker(AudioTrack t){
        AudioDeviceInfo d=t.getRoutedDevice();
        return d!=null&&d.getType()==AudioDeviceInfo.TYPE_BUILTIN_SPEAKER;
    }
    static void run(String[] args)throws Exception{
        require(args.length==0,"args");
        Context ctx=app();AudioManager a=(AudioManager)ctx.getSystemService(Context.AUDIO_SERVICE);
        int observed=a.getStreamVolume(MUSIC);boolean mute=a.isStreamMute(MUSIC);
        int state=spotify(ctx);
        event("checks volume="+observed+" max="+a.getStreamMaxVolume(MUSIC)+" mute="+mute+
              " hdmi="+(!disconnected())+" paused="+(state==PlaybackState.STATE_PAUSED)+" musicActive="+a.isMusicActive());
        require(a.getStreamMaxVolume(MUSIC)==100&&disconnected()&&state==PlaybackState.STATE_PAUSED,"precondition");
        byte[] data=read();
        AudioDeviceInfo preferred=null;
        for(AudioDeviceInfo d:a.getDevices(AudioManager.GET_DEVICES_OUTPUTS)){
            if(d.getType()==AudioDeviceInfo.TYPE_BUILTIN_SPEAKER){preferred=d;break;}
        }
        require(preferred!=null,"missing_speaker");
        require(!mute && observed>0 && observed<=55,"level");
        require(!a.isMusicActive(),"active_audio");
        AudioAttributes attrs=new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA)
                 .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build();
        AudioFormat fmt=new AudioFormat.Builder().setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                 .setChannelMask(AudioFormat.CHANNEL_OUT_MONO).setSampleRate(RATE).build();
        AudioTrack track=new AudioTrack.Builder().setAudioAttributes(attrs).setAudioFormat(fmt)
                 .setTransferMode(AudioTrack.MODE_STATIC).setBufferSizeInBytes(data.length).build();
        HandlerThread thread=new HandlerThread("VoiceCheckEvents");
        thread.start();AtomicBoolean loss=new AtomicBoolean(false);
        AudioFocusRequest focus=new AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
                 .setAudioAttributes(attrs).setAcceptsDelayedFocusGain(false)
                 .setOnAudioFocusChangeListener(change->{if(change<0)loss.set(true);},new Handler(thread.getLooper())).build();
        boolean obtained=false;
        try{
            stage="track";
            require(track.getState()!=AudioTrack.STATE_UNINITIALIZED,"init_track");
            require(track.getStreamType()==MUSIC,"not_music");
            boolean preference=track.setPreferredDevice(preferred);
            require(track.setVolume(0f)==AudioTrack.SUCCESS,"guard_silence");
            require(track.write(data,0,data.length)==data.length,"audio_write");
            require(a.getStreamVolume(MUSIC)==observed&&a.isStreamMute(MUSIC)==mute&&disconnected()&&!a.isMusicActive(),"preplay_changed");
            stage="focus";
            obtained=(a.requestAudioFocus(focus)==AudioManager.AUDIOFOCUS_REQUEST_GRANTED);
            require(obtained,"focus_denied");
            event("focus_granted req=3 preferred="+preference);
            require(spotify(ctx)==2,"spotify_changed");
            track.play();
            long begin=SystemClock.elapsedRealtime();
            while(!speaker(track)&&SystemClock.elapsedRealtime()-begin<155)SystemClock.sleep(4);
            require(speaker(track)&&disconnected()&&!loss.get(),"guard_route");
            require(track.getPlaybackHeadPosition()<RATE*3/10,"late_route");


            require(speaker(track)&&!loss.get()&&track.getPlaybackHeadPosition()<RATE*4/10,"guard_late");
            require(track.setVolume(.70f)==AudioTrack.SUCCESS,"release_silence");
            event("playing type=BUILTIN_SPEAKER volume="+a.getStreamVolume(MUSIC)+" mute="+a.isStreamMute(MUSIC)+" spotify="+spotify(ctx));
            boolean mid=false;
            while(track.getPlaybackHeadPosition()<data.length/2){
                require(SystemClock.elapsedRealtime()-begin<8800,"playback_timeout");
                require(!loss.get()&&speaker(track)&&disconnected(),"route_or_focus_lost");
                require(a.getStreamVolume(MUSIC)==observed&&!a.isStreamMute(MUSIC),"level_changed");
                if(!mid&&track.getPlaybackHeadPosition()>RATE){
                    int s=spotify(ctx);require(s==2,"spotify_active");
                    event("mid type=BUILTIN_SPEAKER volume=unchanged spotify="+s+" frames="+track.getPlaybackHeadPosition());
                    mid=true;
                }
                SystemClock.sleep(25);
            }
            event("audio_complete frames="+track.getPlaybackHeadPosition()+" expected="+data.length/2+" elapsed="+(SystemClock.elapsedRealtime()-begin));
        } finally{
            try{track.setVolume(0f);track.stop();}catch(Throwable ignored){}
            try{track.release();}catch(Throwable ignored){}
            {
                if(obtained)a.abandonAudioFocusRequest(focus);
                thread.quitSafely();
            }
            event("released volume="+a.getStreamVolume(MUSIC)+" mute="+a.isStreamMute(MUSIC)+" spotify="+spotify(ctx));
        }
    }
    public static void main(String[] args){
        try{run(args);System.exit(0);}
        catch(Throwable ex){event("failed stage="+stage+" error="+ex.getClass().getSimpleName());System.exit(2);}
    }
}
