package seed

import "versus/internal/model"

// Users returns the 15 seeded leaderboard users, highest points first.
func Users() []model.User {
	return []model.User{
		user("oracle_ana", 24850, 1912, 0.81),
		user("basis_trader", 21340, 1604, 0.77),
		user("fed_whisperer", 18720, 1388, 0.74),
		user("delta_neutral", 16905, 1247, 0.72),
		user("onchain_owl", 14260, 1031, 0.70),
		user("sharpe_shooter", 12480, 958, 0.69),
		user("macro_maven", 10995, 842, 0.67),
		user("priced_in", 9430, 701, 0.65),
		user("gamma_squeeze", 8120, 655, 0.61),
		user("tail_risk", 6875, 512, 0.63),
		user("kelly_criterion", 5640, 398, 0.60),
		user("carry_trade", 4310, 287, 0.58),
		user("mean_reverter", 3280, 196, 0.56),
		user("contrarian_cat", 2450, 133, 0.54),
		user("late_buzzer", 1620, 47, 0.52),
	}
}

func user(handle string, points, votes int, accuracy float64) model.User {
	return model.User{ID: "u-" + handle, DisplayName: handle, Points: points, VotesCount: votes, Accuracy: accuracy}
}
