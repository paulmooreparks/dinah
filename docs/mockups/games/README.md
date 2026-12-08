# Games mockup

Open `index.html` in a browser from this checkout. It opens on the Games section with no query string. Every player, bio and usage figure is invented, and nothing calls a provider; a small betting engine plays the model seats at random, always choosing one of the legal moves.

The bar above the window belongs to the mockup. It switches between a maximised window and a floating one, and between the light and dark themes. A floating window is drawn at 55% of the desktop's width and 75% of its height, which is where `pudl-windows.js` (the cascade in its placement function) opens a new floating window. Under 760 pixels wide the window is always maximised.

Games is a Dinah extension (plan decision G8), so everything under the window's title bar is the extension's own frame, drawn with the host's PUDL assets, and its toolbar runs edge to edge inside the frame as the Git extension's does. `poker.css` is pudl-poker 0.6.1's stylesheet, copied unchanged so that the table keeps what Paul approved on the site; `games.css` adds the window, the Games section, the new-table form and the plate's usage line.

## What to try

1. In the Games section, the games are listed on the left (Hold 'Em, with Spades and Bridge marked Coming) and the tables fill the rest.
2. New Table opens the form. Add seats up to six, make one of them You, pick providers and models, and leave the usage cap empty or set one. Open Table starts it.
3. Friday Night opens on your turn: Pip has raised to 60, so Fold, Call 60 and a raise from 100 are offered and Check is not. Use the slider, Min, Half Pot, Pot and All In, then play on.
4. The info button on a seat's plate opens its bio, usage and Remove After Hand.
5. Model Night is a table of models only. Show Every Hand turns every card up and adds each move's reasoning to Moves. Pause takes effect when the hand ends. Close the window and it pauses at once; Games, at the bottom of the desk, opens it again and play resumes.
6. Settings changes the pace, the seconds a model has to move, the usage cap and talk between hands.
7. End Game finishes the game when the hand ends; Heads Up shows the final standings.

## Check

`node docs/mockups/games/check.cjs` runs hidden headless Edge under the shared browser lock, at 1440 by 900, 1920 by 1080 and 390 by 844, maximised and floating, in both themes. It checks the first state, the form's limits, the legal moves, that no control waits for hover, that nothing overflows, and that no plate, bet, tab or toolbar button moves while a table plays or when Pause changes its words. Pictures and `results.json` go to the temporary folder's `games-mockup` directory.
