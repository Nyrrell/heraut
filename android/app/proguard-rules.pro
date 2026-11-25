# OkHttp ships its own rules.

# The WebView's bridge (MainActivity.Bridge, window.HerautApp): its methods
# are called by name from JavaScript.
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}
