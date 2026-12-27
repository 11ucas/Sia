package app.sia.helper.apps;

import android.content.Intent;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.drawable.Drawable;

import app.sia.helper.FakeContext;
import app.sia.helper.Ln;
import app.sia.helper.protocol.Messages;

import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

public final class AppCatalog {
    private AppCatalog() {}

    public static List<Messages.AppEntry> listLaunchable() {
        PackageManager pm = waitForPackageManager();
        if (pm == null) {
            throw new IllegalStateException("PackageManager unavailable");
        }
        Intent launcher = new Intent(Intent.ACTION_MAIN);
        launcher.addCategory(Intent.CATEGORY_LAUNCHER);
        List<ResolveInfo> resolved = pm.queryIntentActivities(launcher, 0);
        Map<String, Messages.AppEntry> unique = new LinkedHashMap<>();
        for (ResolveInfo info : resolved) {
            if (info.activityInfo == null || info.activityInfo.packageName == null) {
                continue;
            }
            String pkg = info.activityInfo.packageName;
            if (unique.containsKey(pkg)) {
                continue;
            }
            Messages.AppEntry entry = new Messages.AppEntry();
            entry.packageName = pkg;
            CharSequence label = info.loadLabel(pm);
            entry.label = label == null ? pkg : label.toString();
            ApplicationInfo appInfo = info.activityInfo.applicationInfo;
            entry.system = appInfo != null && (appInfo.flags & ApplicationInfo.FLAG_SYSTEM) != 0;
            unique.put(pkg, entry);
        }
        List<Messages.AppEntry> apps = new ArrayList<>(unique.values());
        Collections.sort(apps, new Comparator<Messages.AppEntry>() {
            @Override
            public int compare(Messages.AppEntry a, Messages.AppEntry b) {
                return a.label.compareToIgnoreCase(b.label);
            }
        });
        return apps;
    }

    private static PackageManager waitForPackageManager() {
        for (int i = 0; i < 20; i++) {
            PackageManager pm = FakeContext.get().getPackageManager();
            if (pm != null) {
                return pm;
            }
            try {
                Thread.sleep(250);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return null;
            }
        }
        return FakeContext.get().getPackageManager();
    }

    public static byte[] iconPng(String packageName) {
        if (packageName == null || packageName.isEmpty()) {
            return new byte[0];
        }
        PackageManager pm = waitForPackageManager();
        if (pm == null) {
            return new byte[0];
        }
        try {
            Drawable drawable = pm.getApplicationIcon(packageName);
            int size = 96;
            Bitmap bitmap = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888);
            Canvas canvas = new Canvas(bitmap);
            drawable.setBounds(0, 0, size, size);
            drawable.draw(canvas);
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            bitmap.compress(Bitmap.CompressFormat.PNG, 100, out);
            bitmap.recycle();
            return out.toByteArray();
        } catch (Throwable t) {
            Ln.w("icon " + packageName + " failed: " + t.getMessage());
            return new byte[0];
        }
    }

    public static Intent launchIntent(String packageName) {
        PackageManager pm = waitForPackageManager();
        Intent intent = pm.getLaunchIntentForPackage(packageName);
        if (intent == null) {
            intent = new Intent(Intent.ACTION_MAIN);
            intent.addCategory(Intent.CATEGORY_LAUNCHER);
            intent.setPackage(packageName);
            List<ResolveInfo> list = pm.queryIntentActivities(intent, 0);
            if (list == null || list.isEmpty()) {
                return null;
            }
            intent.setClassName(packageName, list.get(0).activityInfo.name);
        }
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        return intent;
    }
}
