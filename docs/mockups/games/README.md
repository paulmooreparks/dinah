# Hold 'Em, Spades and Bridge mockup

Open `index.html` in a browser from this checkout. It opens on the Hold 'Em window with no query string. Every player, bio and usage figure is invented, and nothing calls a provider; a small betting engine plays the model seats at random, always choosing one of the legal moves.

Each game is a Dinah extension of its own (plan decisions G8 and G10 to G12). Everything under the window's title bar is the extension's frame, drawn with the host's PUDL assets, and its toolbar runs edge to edge inside the frame as the Git extension's does. Dinah's bar, its launcher and the toast belong to the host and are drawn outside the frame. `poker.css` is pudl-poker 0.6.1's stylesheet, copied unchanged so that the table keeps what Paul approved on the site; `games.css` adds the rest.

The bar above Dinah's belongs to the mockup. It switches between a maximised window and a floating one, and between the light and dark themes. A floating window is drawn at 55% of the desktop's width and 75% of its height, which is where `pudl-windows.js` opens a new floating window (the cascade in its placement function). Under 760 pixels wide the window is always maximised. In a window under 900 pixels wide, such as a floating one on a 1440 screen, Moves, Hands and Players sit behind a toggle at the felt's top right, so the felt and the person's moves have the whole width. Under 1200 pixels the seat at the foot of the table has its cards beside its plate, so they never reach the board. A line of talk sits on the free side of its own seat, clear of every plate, card, bet and the moves; where no place is clear it shortens to one line or is left off the felt, and the whole line is always in Moves and the seat's details.

## What to try

1. Launcher, in Dinah's bar, opens on the Games category, which holds Hold 'Em. Choosing it opens the Hold 'Em window.
2. The Hold 'Em window lists its tables. New Table opens the form: add seats up to six, make one of them You, pick providers and models, and leave the usage cap empty or set one. Starting chips stop at 100 big blinds.
3. Friday Night opens on your turn. Pip has raised to 60, so Fold, Call 60 and a raise from 100 are offered and Check is not. Use the slider, Min, Half Pot, Pot and All In, then play on.
4. While a table is open, Dinah's bar has its Table menu, with Pause, End Game and Add a Player.
5. The first time a model is asked in a run, Dinah's toast says which extension is using which providers. Tick Don't show this again before dismissing it and it stays away; reloading the page stands for a new run of Dinah.
6. The info button on a seat's plate opens its bio, usage and Remove After Hand.
7. Model Night is a table of models only, and it opens paused, so Play starts it. Show Every Hand turns every card up and adds each move's reasoning to Moves. Pause takes effect when the hand ends. Closing the window, or going back to the list, pauses the table at once. Opening it again never restarts it; only Play does. A new table starts playing as soon as it is opened.
8. Settings changes the pace, the seconds a model has to move, the usage cap and talk between hands. End Game finishes the game when the hand ends, and Heads Up shows the final standings.

## Spades

Open `spades.html`, or choose Spades in the launcher's Games category. Spades is an extension of its own, and it shares the host's parts with Hold 'Em through `host.js`: the launcher, the Table menu, the first-use toast, the placing of talk and the review bar. A change to any of those is made once for both games.

1. The Spades window lists its tables. New Table has exactly four seats, North and South against East and West, a hand limit of 100 and no buy-in.
2. Sunday Spades opens on your bid. Nil and 1 to 13 are offered, with no 0. Your hand is face up along the bottom.
3. After you bid, the models play. On your turn only the cards you may play can be pressed, and the rest are greyed.
4. The score above the felt shows each partnership's bid, tricks, score and bags, and whether spades are broken.
5. Model Spades is a table of models only. It opens paused, and Play starts it. Show Every Hand lists each seat's hand under the score and adds each move's reasoning to Moves. Where the felt is too short for the trick's cross, the trick is laid out in a row across the middle, each card marked with who played it, so its cards never touch a plate and are never less than half the height of a card in hand. Closing the window pauses it, and reopening never restarts it.
6. Long Night ended at the hand limit, and Quick Game was won on points. Each shows the winning partnership.

## Bridge

Open `bridge.html`, or choose Bridge in the launcher's Games category. Bridge is Chicago bridge, an extension of its own on the same shared host script.

1. The Bridge window lists its tables. New Table has four seats in two partnerships and a hand limit of 20 deals, counting deals that are passed out, with no buy-in and no other settings.
2. Tuesday Bridge opens on your call; East dealt and passed. The auction is the usual four columns with the dealer marked. The bidding box offers a level, then the strains that level allows, then Pass, and Double or Redouble only where allowed.
3. Bid 1♠ and pass when it comes back. The contract, the declarer, any doubling and who is vulnerable show above the felt.
4. After the opening lead the dummy lies face up beside its seat. On the dummy's turn you play from it: its legal cards are raised and your own hand is greyed. On a phone-width window the dummy has a row of its own under the felt.
5. Late Round has you as the dummy. The declarer plays your cards, and you press nothing.
6. The Score tab is the Chicago score sheet: the round's four deals with the dealer, who is vulnerable, the contract and each side's score, the part scores carried and the totals.
7. Model Bridge is a table of models only, with Show Every Hand. Club Night shows the winning partnership, and Even Match a shared win.

## Check

`node docs/mockups/games/check.cjs` runs hidden headless Edge under the shared browser lock, at 1440 by 900, 1920 by 1080 and 390 by 844, maximised and floating, in both themes. It checks the first state, the launcher, the form's limits, the legal moves, the Table menu, the toast, that no control waits for hover, that nothing overflows, that no plate, bet, tab or toolbar button moves while a table plays or when Pause changes its words, and that at every size each of the person's moves lies inside the window, no card touches the board or the pot label, no bet touches a plate or the board, no two plates touch, no info button touches its name, no line of talk lies over a plate, card, bet, the board, the pot or the moves or out of view, the moves cover no plate, and no text on a plate or in the status bar is cut short. Pictures and `results.json` go to the temporary folder's `games-mockup` directory.
