/* Optional WebKitGTK host for the Linux KIKI desktop. */
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdio.h>
#include <string.h>

static gboolean close_window(GtkWidget *window, GdkEvent *event, gpointer data) {
    GtkWidget *dialog = gtk_message_dialog_new(GTK_WINDOW(window), GTK_DIALOG_MODAL,
        GTK_MESSAGE_QUESTION, GTK_BUTTONS_YES_NO, "%s", "저장하지 않은 변경은 사라질 수 있습니다. KIKI Editor를 종료할까요?");
    gint answer = gtk_dialog_run(GTK_DIALOG(dialog));
    gtk_widget_destroy(dialog);
    return answer != GTK_RESPONSE_YES;
}

int main(int argc, char **argv) {
    char uri[4096];
    if (!fgets(uri, sizeof(uri), stdin)) return 1;
    uri[strcspn(uri, "\r\n")] = '\0';
    if (strncmp(uri, "http://127.0.0.1:", 17) != 0) return 1;
    if (!gtk_init_check(&argc,&argv)) return 2;
    GtkWidget *window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), "KIKI Editor");
    gtk_window_set_default_size(GTK_WINDOW(window), 1380, 824);
    WebKitWebView *view = WEBKIT_WEB_VIEW(webkit_web_view_new());
    gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(view));
    g_signal_connect(window,"delete-event",G_CALLBACK(close_window),NULL);
    g_signal_connect(window,"destroy",G_CALLBACK(gtk_main_quit),NULL);
    webkit_web_view_load_uri(view, uri);
    gtk_widget_show_all(window);
    gtk_main();
    return 0;
}
