/* global self */
// Shows Nexus Chat notifications in the browser (docs/push-notifications.md §6).
//
// A push holds only encrypted data (§2.4): the archive copy of the message,
// or which message to fetch. This worker cannot decrypt it, so it shows a
// notification without the message's text; opening it opens the app,
// which fetches and decrypts as usual.
self.addEventListener("push", (event) => {
  event.waitUntil(
    self.registration.showNotification("Nexus Chat", {
      body: "New message",
      tag: "nexus-chat-message",
      renotify: true,
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((windows) => {
      const open = windows.find((window) => "focus" in window);
      return open !== undefined ? open.focus() : self.clients.openWindow("/");
    }),
  );
});
