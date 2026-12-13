# Attribution

This fork of [dank/rlapi](https://github.com/dank/rlapi/tree/7d5a3f22612ff62a8c39dae5ec1cc7852e4b50ed) retains the upstream MIT license in [LICENSE](LICENSE).

The changes to device authorization, HTTP and WebSocket timeouts, pending request cleanup and the corresponding SDK tests are based on [kaorukowaguri67/rlapi at 15c60c6](https://github.com/kaorukowaguri67/rlapi/tree/15c60c6cb9fbca80633af2462951365f9a8a0432) under the same MIT license. Its rank calculations, session maintenance and 3D demo informed the single-user implementation. This fork uses local files in place of its hosted worker and includes a new interface and local replay decoder.

Browser libraries are distributed with their original licenses.

- [three.js](https://github.com/mrdoob/three.js/tree/r169) 0.169.0, MIT, [license](cmd/server/web/lib/three.LICENSE.txt)
- [@rlrml/subtr-actor](https://github.com/rlrml/subtr-actor) 3.1.2, MIT, [license](cmd/server/web/lib/subtr-actor.LICENSE.txt)

The demo uses generated motion, generic vehicles and an original arena. No game assets or player replays are bundled.
